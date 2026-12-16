package api

import (
	"net/http/httptest"
	"testing"
)

func TestSecurityPolicyBounds(t *testing.T) {
	for p, want := range map[loginPolicy]bool{
		{1, 1, 3}: true, {720, 30, 30}: true, {0, 1, 3}: false, {721, 1, 3}: false, {1, 31, 3}: false, {1, 0, 3}: false, {1, 1, 2}: false, {1, 1, 31}: false,
	} {
		if p.valid() != want {
			t.Errorf("wrong validation for %+v", p)
		}
	}
}

func TestSensitiveActions(t *testing.T) {
	for _, path := range []string{"/api/settings/security", "/api/users/u", "/api/projects/p/members/u", "/api/auth/2fa/recovery", "/api/tokens", "/api/roles/r"} {
		if !sensitive("DELETE", path) || sensitive("GET", path) {
			t.Error(path)
		}
	}
}

func TestAuditQuery(t *testing.T) {
	f, err := activityFilter(httptest.NewRequest("GET", "/api/activity?actor=test&projectId=p&from=2026-01-01T00:00:00Z&result=failure", nil))
	if err != nil || f.Actor != "test" || f.Project != "p" || f.From == nil || f.Result != "failure" {
		t.Fatal(f, err)
	}
	if _, err := activityFilter(httptest.NewRequest("GET", "/api/activity?until=bad", nil)); err == nil {
		t.Fatal("invalid date accepted")
	}
}
