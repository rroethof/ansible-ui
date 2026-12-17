package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

type auditKey struct{}
type auditContext struct {
	actor, project, id, target string
	recorded                   bool
}

func setAuditActor(r *http.Request, name string) {
	if a, ok := r.Context().Value(auditKey{}).(*auditContext); ok {
		a.actor = name
	}
}

func withProject(ctx context.Context, id string) context.Context {
	if a, ok := ctx.Value(auditKey{}).(*auditContext); ok {
		a.project = id
	}
	return ctx
}

func withRun(ctx context.Context, run *model.Run) context.Context {
	return context.WithValue(ctx, auditKey{}, &auditContext{project: run.ProjectID, id: run.ID})
}

func auditAction(p string) string {
	switch {
	case p == "/api/auth/login" || strings.HasSuffix(p, "/callback") || p == "/api/auth/saml/acs":
		return "auth.login"
	case p == "/api/auth/verify":
		return "auth.verify"
	case strings.HasPrefix(p, "/api/auth/2fa/"):
		return "auth.factor"
	case strings.HasPrefix(p, "/api/settings/"):
		return "settings.change"
	case strings.HasPrefix(p, "/api/tokens"), strings.HasPrefix(p, "/api/services"):
		return "token.change"
	case strings.HasPrefix(p, "/api/users"):
		return "user.change"
	case strings.HasPrefix(p, "/api/roles") || strings.Contains(p, "/members"):
		return "permission.change"
	}
	return ""
}

func (s *Server) auditRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		a := &auditContext{id: store.NewID("req")}
		w.Header().Set("X-Request-ID", a.id)
		if p := strings.Split(r.URL.Path, "/"); len(p) > 3 && p[2] == "projects" && strings.HasPrefix(p[3], "prj_") {
			a.project = p[3]
		}
		ctx := context.WithValue(r.Context(), auditKey{}, a)
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r.WithContext(ctx))
		action := auditAction(r.URL.Path)
		if action == "" || (r.Method == "GET" && action != "auth.login") {
			return
		}
		failed := sw.status >= 400 || strings.Contains(sw.Header().Get("Location"), "sso_error=")
		if failed {
			result := "failure"
			if sw.status == 429 {
				result = "throttled"
			} else if sw.status == 428 {
				result = "verification_required"
			}
			actor := a.actor
			if actor == "" {
				actor = "anonymous"
			}
			if a.target == "" {
				a.target = strings.Split(action, ".")[0]
			}
			s.saveEvent(ctx, actor, action, a.target, "", result)
		} else if !a.recorded && action == "settings.change" {
			s.recordActivity(ctx, a.actor, action, "settings", "")
		}
	})
}

func activityFilter(r *http.Request) (store.ActivityFilter, error) {
	q := r.URL.Query()
	f := store.ActivityFilter{Actor: q.Get("actor"), Project: q.Get("projectId"), Action: q.Get("action"), Result: q.Get("result"), Category: q.Get("category"), Search: q.Get("search")}
	for key, target := range map[string]**time.Time{"from": &f.From, "until": &f.Until} {
		if raw := q.Get(key); raw != "" {
			v, e := time.Parse(time.RFC3339, raw)
			if e != nil {
				return f, e
			}
			*target = &v
		}
	}
	return f, nil
}

func (s *Server) handleListActivity(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	f, err := activityFilter(r)
	if err != nil {
		writeErr(w, 400, "Invalid time range")
		return
	}
	if u := currentUser(r); u.Role != model.RoleAdmin {
		f.Actor = u.Username
	}
	acts := []*model.Activity{}
	err = s.store.FilterActivity(r.Context(), f, limit, func(a *model.Activity) error { acts = append(acts, a); return nil })
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, acts)
}

func (s *Server) actor(ctx context.Context) string {
	if u, ok := ctx.Value(userKey).(*model.User); ok && u != nil {
		return u.Username
	}
	return ""
}

func (s *Server) recordActivity(ctx context.Context, actor, action, target, detail string) {
	s.saveEvent(ctx, actor, action, target, detail, "success")
}

func (s *Server) saveEvent(ctx context.Context, actor, action, target, detail, result string) {
	if actor == "" {
		actor = s.actor(ctx)
	}
	a := &model.Activity{Actor: actor, Action: action, Target: target, Detail: detail, Result: result}
	if meta, ok := ctx.Value(auditKey{}).(*auditContext); ok {
		if a.Actor == "" {
			a.Actor = meta.actor
		}
		a.Project = meta.project
		a.Correlation = meta.id
		meta.recorded = true
	}
	if err := s.store.AddActivity(ctx, a); err != nil {
		s.log.Warn("activity record failed", "action", action)
		return
	}
	s.emitAudit(a)
	s.events.Publish(map[string]any{"type": "activity"})
}
