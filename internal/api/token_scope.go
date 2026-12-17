package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

type tokenKey struct{}

func scopedToken(ctx context.Context) bool { return ctx.Value(tokenKey{}) != nil }

func restrictGrant(owner store.Grant, t *model.APIToken) store.Access {
	if !canIssue(owner, false) {
		return store.Access{}
	}
	g := store.Grant{Role: "viewer", Source: "token", Caps: []string{model.CapView}}
	if t.AllowRun && slices.Contains(owner.Caps, model.CapRun) {
		g.Role = "operator"
		g.Caps = append(g.Caps, model.CapRun)
	}
	return store.Access{t.ProjectID: g}
}

func tokenRoute(r *http.Request, run bool) bool {
	if r.URL.RawPath != "" || strings.Contains(r.URL.Path, "//") {
		return false
	}
	if r.Method == "POST" && r.URL.Path == "/api/mcp" {
		return true
	}
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 3 || parts[1] != "api" {
		return false
	}
	if r.Method == "POST" {
		return run && len(parts) == 5 && parts[2] == "templates" && parts[3] != "" && parts[4] == "run"
	}
	if r.Method != "GET" {
		return false
	}
	switch parts[2] {
	case "stats", "insights":
		return len(parts) == 3
	case "projects", "runs", "templates":
		return len(parts) == 3 || len(parts) == 4 && parts[3] != "" && parts[3] != "export" && parts[3] != "all"
	}
	return false
}

func (s *Server) serveScoped(next http.Handler, w http.ResponseWriter, r *http.Request, u *model.User, t *model.APIToken) {
	ctx := withProject(r.Context(), t.ProjectID)
	access := restrictGrant(s.ownerGrant(ctx, u, t.ProjectID), t)
	// Never carry the owner's global role or another project's grants into the handler.
	actor := u.Username
	if t.ServiceID != "" {
		actor = "service:" + t.ServiceID
	}
	setAuditActor(r, actor)
	grant := access[t.ProjectID]
	if len(grant.Caps) == 0 || !tokenRoute(r, slices.Contains(grant.Caps, model.CapRun)) {
		s.saveEvent(ctx, actor, "token.denied", t.ID, "", "failure")
		writeErr(w, 403, "Outside token scope")
		return
	}
	principal := &model.User{ID: u.ID, Username: actor, Role: model.RoleUser}
	if t.ServiceID != "" {
		principal.ID = t.ServiceID
	}
	ctx = context.WithValue(store.WithAccess(ctx, access), userKey, principal)
	ctx = context.WithValue(ctx, tokenKey{}, t.ID)
	sw := &statusWriter{ResponseWriter: w, status: 200}
	w.Header().Set("Cache-Control", "no-store")
	next.ServeHTTP(sw, r.WithContext(ctx))
	result := "success"
	if sw.status >= 400 {
		result = "failure"
	}
	action := "token.read"
	if r.URL.Path == "/api/mcp" {
		action = "token.mcp"
	} else if r.Method == "POST" {
		action = "token.launch"
	}
	s.saveEvent(ctx, actor, action, t.ID, "", result)
}
