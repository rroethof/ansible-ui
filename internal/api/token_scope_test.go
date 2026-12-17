package api

import (
	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestScopeIntersection(t *testing.T) {
	for _, role := range []string{"", "viewer", "editor", "admin", "custom"} {
		for _, run := range []bool{false, true} {
			grant := store.ResolveGrant(false, "private", role, "", []string{"manage", "view"})
			a := restrictGrant(grant, &model.APIToken{ProjectID: "project", AllowRun: run})
			g := a["project"]
			if len(a) > 1 || len(a["other"].Caps) > 0 || slices.Contains(g.Caps, "edit") || slices.Contains(g.Caps, "manage") ||
				slices.Contains(g.Caps, "run") != (run && (role == "editor" || role == "admin")) || slices.Contains(g.Caps, "view") != (role != "") {
				t.Fatal(role, run, a)
			}
		}
	}
}
func TestScopedRoutes(t *testing.T) {
	for _, p := range []string{"/api/services", "/api/users", "/api/tokens", "/api/settings/security", "/api/runs/export", "/api/projects/p/members", "/api/runs/r/secrets", "/ws/events", "/api/templates/t/run/extra"} {
		for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
			if tokenRoute(httptest.NewRequest(method, p, nil), true) {
				t.Fatal(method, p)
			}
		}
	}
	if !sensitive("POST", "/api/services/s/tokens") || !sensitive("DELETE", "/api/services/s") {
		t.Fatal("service administration requires verification")
	}
	r := httptest.NewRequest("POST", "/api/templates/t/run", nil)
	if tokenRoute(r, false) || !tokenRoute(r, true) {
		t.Fatal("template launch")
	}
}
