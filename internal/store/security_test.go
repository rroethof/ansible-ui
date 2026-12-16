package store

import (
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
)

func TestAuditRedaction(t *testing.T) {
	for _, action := range []string{"token.created", "token.revoked", "syslog.updated", "smtp.updated", "repository.created", "auth.recovery"} {
		a := model.Activity{ID: "event", Actor: "user", Action: action, Target: "target", Detail: "secret"}
		sanitizeEvent(&a)
		if a.Detail != "" || a.Correlation != "event" {
			t.Errorf("unsafe detail or missing correlation for %s", action)
		}
		if action != "repository.created" && action != "auth.recovery" && a.Target != "user" {
			t.Error(action)
		}
	}
}
