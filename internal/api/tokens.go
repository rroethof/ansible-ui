package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

func (s *Server) ownerGrant(ctx context.Context, u *model.User, pid string) store.Grant {
	if u.Role == model.RoleAdmin {
		return store.ResolveGrant(true, "", "", "", nil)
	}
	grants, err := s.store.Grants(ctx, u.ID)
	if err != nil {
		return store.Grant{}
	}
	return grants[pid]
}

func canIssue(g store.Grant, run bool) bool {
	return slices.Contains(g.Caps, model.CapView) && (!run || slices.Contains(g.Caps, model.CapRun))
}

func (s *Server) services(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	switch r.Method {
	case "GET":
		accounts, err := s.store.Services(ctx)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		writeJSON(w, 200, accounts)
	case "POST":
		var a model.ServiceAccount
		if decodeJSON(r, &a) != nil {
			writeErr(w, 400, "Invalid service account")
			return
		}
		a.Name = strings.TrimSpace(a.Name)
		a.Purpose = strings.TrimSpace(a.Purpose)
		if a.Name == "" || len(a.Name) > 80 || strings.ContainsAny(a.Name, "\r\n") || a.Purpose == "" || len(a.Purpose) > 500 || a.OwnerID == "" || a.ProjectID == "" {
			writeErr(w, 400, "Name, purpose, owner and project are required")
			return
		}
		owner, e := s.store.GetUser(ctx, a.OwnerID)
		if e != nil || !canIssue(s.ownerGrant(ctx, owner, a.ProjectID), a.AllowRun) {
			writeErr(w, 403, "Owner lacks the selected project permissions")
			return
		}
		a.Owner = owner.Username
		if err := s.store.CreateService(ctx, &a); err != nil {
			writeErr(w, 409, "Check the name, active owner and project")
			return
		}
		s.recordActivity(withProject(ctx, a.ProjectID), "", "token.serviceCreated", a.ID, "")
		writeJSON(w, 201, a)
	case "DELETE":
		a, e := s.store.Service(ctx, r.PathValue("service"))
		if e != nil {
			writeErr(w, 404, "Service account not found")
			return
		}
		if e = s.store.DeleteService(ctx, a.ID); e != nil {
			s.handleStoreErr(w, e)
			return
		}
		s.recordActivity(withProject(ctx, a.ProjectID), "", "token.serviceDeleted", a.ID, "")
		w.WriteHeader(204)
	}
}

// Personal token management is owner-only. Service tokens are administered
// separately, even when the administrator is also the service owner.
func (s *Server) manageTokens(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	sid, id := r.PathValue("service"), r.PathValue("id")
	owner := currentUser(r)
	var a model.ServiceAccount
	var err error
	if sid != "" {
		if !s.requireAdmin(w, r) {
			return
		}
		a, err = s.store.Service(ctx, sid)
		if err != nil {
			writeErr(w, 404, "Service account not found")
			return
		}
		owner, err = s.store.GetUser(ctx, a.OwnerID)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
	}
	if r.Method == "GET" {
		ts, e := s.store.ListTokens(ctx, owner.ID, sid)
		if e != nil {
			s.handleStoreErr(w, e)
			return
		}
		writeJSON(w, 200, ts)
		return
	}
	var old *model.APIToken
	if id != "" {
		ts, e := s.store.ListTokens(ctx, owner.ID, sid)
		if e != nil {
			s.handleStoreErr(w, e)
			return
		}
		for _, t := range ts {
			if t.ID == id {
				old = t
				break
			}
		}
		if old == nil {
			writeErr(w, 404, "Token not found")
			return
		}
		if r.Method == "DELETE" {
			if e = s.store.DeleteToken(ctx, id, owner.ID, sid); e != nil {
				s.handleStoreErr(w, e)
				return
			}
			s.recordActivity(withProject(ctx, old.ProjectID), "", "token.revoked", id, "")
			w.WriteHeader(204)
			return
		}
		if old.ProjectID == "" {
			writeErr(w, 409, "Replace this legacy token with a scoped token")
			return
		}
	}
	var in struct {
		Name        string `json:"name"`
		ProjectID   string `json:"projectId"`
		AllowRun    bool   `json:"allowRun"`
		ExpiresDays int    `json:"expiresDays"`
	}
	if decodeJSON(r, &in) != nil || in.ExpiresDays < 1 || in.ExpiresDays > 365 {
		writeErr(w, 400, "Choose an expiry of 1–365 days")
		return
	}
	if old != nil {
		in.Name, in.ProjectID, in.AllowRun = old.Name, old.ProjectID, old.AllowRun
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 100 || in.ProjectID == "" {
		writeErr(w, 400, "Token name and project are required")
		return
	}
	if sid != "" && (in.ProjectID != a.ProjectID || in.AllowRun && !a.AllowRun) || !canIssue(s.ownerGrant(ctx, owner, in.ProjectID), in.AllowRun) {
		writeErr(w, 403, "Token exceeds assigned permissions")
		return
	}
	if _, err = s.store.GetProject(ctx, in.ProjectID); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		writeErr(w, 500, "Token generation failed")
		return
	}
	secret := "aui_" + hex.EncodeToString(raw)
	exp := time.Now().Add(time.Duration(in.ExpiresDays) * 24 * time.Hour)
	t := &model.APIToken{UserID: owner.ID, ServiceID: sid, ProjectID: in.ProjectID, AllowRun: in.AllowRun, Name: in.Name, Prefix: secret[:12], ExpiresAt: &exp}
	action := "token.created"
	if old == nil {
		err = s.store.CreateToken(ctx, t, hashToken(secret))
	} else {
		t, err = s.store.RotateToken(ctx, owner.ID, sid, id, hashToken(secret), secret[:12], exp)
		action = "token.rotated"
	}
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	t.Token = secret
	s.recordActivity(withProject(ctx, t.ProjectID), "", action, t.ID, "")
	writeJSON(w, 201, t)
}
