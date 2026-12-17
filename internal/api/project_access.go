package api

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

func (s *Server) scopeAccess(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if !scopedToken(r.Context()) && u != nil && u.Role != model.RoleAdmin && !strings.HasPrefix(r.URL.Path, "/api/auth/") {
			a, err := s.store.Grants(r.Context(), u.ID)
			if err != nil {
				writeErr(w, 503, "project access unavailable")
				return
			}
			r = r.WithContext(store.WithAccess(r.Context(), a))
		}
		next.ServeHTTP(w, r)
	})
}

func allowed(ctx context.Context, id, cap string) bool {
	a := store.AccessFor(ctx)
	return a == nil || slices.Contains(a[id].Caps, cap)
}
func visible[T any](r *http.Request, items []*T, project func(*T) string) []*T {
	out := items[:0]
	for _, v := range items {
		if id := project(v); id == "" || allowed(r.Context(), id, model.CapView) {
			out = append(out, v)
		}
	}
	return out
}
func nullableID(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Resolve the parent from the stored resource, never from a client-supplied scope.
func (s *Server) scoped(kind, cap string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if currentUser(r) == nil {
			writeErr(w, 401, "authentication required")
			return
		}
		if currentUser(r).Role == model.RoleAdmin {
			next(w, r)
			return
		}
		id := r.PathValue("id")
		var pid string
		shared := false
		switch kind {
		case "projects":
			pid = id
		case "templates":
			if t, e := s.store.GetTemplate(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "runs":
			if t, e := s.store.GetRun(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "inventories":
			if t, e := s.store.GetInventory(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "workflows":
			if t, e := s.store.GetWorkflow(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "workflow-runs":
			if t, e := s.store.GetWorkflowRun(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "schedules":
			if t, e := s.store.GetSchedule(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "integrations":
			if t, e := s.store.GetIntegration(ctx, id); e == nil {
				pid = t.ProjectID
			}
		case "repositories":
			if t, e := s.store.GetRepository(ctx, id); e == nil {
				pid = nullableID(t.ProjectID)
				shared = pid == ""
			}
		case "credentials":
			if t, e := s.store.GetCredential(ctx, id); e == nil {
				pid = nullableID(t.ProjectID)
				shared = pid == ""
			}
		case "environments":
			if t, e := s.store.GetEnvironment(ctx, id); e == nil {
				pid = nullableID(t.ProjectID)
				shared = pid == ""
			}
		case "views":
			if t, e := s.store.GetTemplateView(ctx, id); e == nil {
				pid = nullableID(t.ProjectID)
				shared = pid == ""
			}
		case "notifications":
			if !s.requireAdmin(w, r) {
				return
			}
			if t, e := s.store.GetNotificationChannel(ctx, id); e == nil {
				pid = nullableID(t.ProjectID)
				shared = pid == ""
			}
		}
		if !shared && (pid == "" || !s.requireProjectCap(w, r, pid, cap)) {
			if pid == "" {
				writeErr(w, 404, "resource unavailable")
			}
			return
		}
		next(w, r)
	}
}
func (s *Server) visibility(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Visibility string `json:"visibility"`
	}
	if decodeJSON(r, &in) != nil || !slices.Contains([]string{"private", "internal", "open"}, in.Visibility) {
		writeErr(w, 400, "Invalid visibility")
		return
	}
	id := r.PathValue("id")
	if _, err := s.store.GetProject(r.Context(), id); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if err := s.store.SetVisibility(r.Context(), id, in.Visibility); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), "", "member.visibility", in.Visibility, "")
	w.WriteHeader(204)
}

func (s *Server) candidates(w http.ResponseWriter, r *http.Request) {
	if !s.requireProjectCap(w, r, r.PathValue("id"), model.CapManage) {
		return
	}
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	list := []map[string]string{}
	for _, u := range users {
		if !u.Suspended {
			list = append(list, map[string]string{"id": u.ID, "username": u.Username})
		}
	}
	writeJSON(w, 200, list)
}

// Check persisted references while the requesting user is available. Scheduled
// work may later execute without the browser's request context.
func (s *Server) checkLinks(w http.ResponseWriter, r *http.Request, inventories []string, env string, credentials []string) bool {
	if currentUser(r).Role == model.RoleAdmin {
		return true
	}
	ctx := r.Context()
	deny := func() bool { writeErr(w, 403, "linked resource unavailable"); return false }
	for _, id := range inventories {
		if id == "" {
			continue
		}
		inv, err := s.store.GetInventory(ctx, id)
		if err != nil || !allowed(ctx, inv.ProjectID, model.CapRun) {
			return deny()
		}
	}
	if env != "" {
		e, err := s.store.GetEnvironment(ctx, env)
		if err != nil || e.ProjectID != nil && !allowed(ctx, *e.ProjectID, model.CapRun) {
			return deny()
		}
	}
	for _, id := range credentials {
		if id == "" {
			continue
		}
		c, err := s.store.GetCredential(ctx, id)
		if err != nil || c.OwnerUserID != nil && *c.OwnerUserID != currentUser(r).ID || c.ProjectID != nil && !allowed(ctx, *c.ProjectID, model.CapRun) {
			return deny()
		}
	}
	return true
}
func (s *Server) checkTemplateLinks(w http.ResponseWriter, r *http.Request, t *model.Template) bool {
	if t.BuildTemplateID != nil && *t.BuildTemplateID != "" {
		b, err := s.store.GetTemplate(r.Context(), *t.BuildTemplateID)
		if err != nil || !allowed(r.Context(), b.ProjectID, model.CapRun) {
			writeErr(w, 403, "build template unavailable")
			return false
		}
	}
	return s.checkLinks(w, r, append([]string{nullableID(t.InventoryID)}, t.InventoryIDs...), nullableID(t.EnvironmentID), append([]string{nullableID(t.VaultCredentialID)}, t.Vaults...))
}
