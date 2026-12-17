package webui

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSecurityContact(t *testing.T) {
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest("GET", "/.well-known/security.txt", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("unexpected response %d %v", w.Code, w.Header())
	}
	body := w.Body.String()
	for _, line := range []string{"Contact: mailto:security@roethof.net", "Policy: https://github.com/rroethof/ansible-ui/blob/master/SECURITY.md"} {
		if !strings.Contains(body, line+"\n") {
			t.Errorf("missing %s", line)
		}
	}
	_, rest, ok := strings.Cut(body, "Expires: ")
	expiry, _, _ := strings.Cut(rest, "\n")
	until, err := time.Parse(time.RFC3339, expiry)
	if !ok || err != nil || !until.After(time.Now()) {
		t.Fatal("renew security.txt before release")
	}
}
