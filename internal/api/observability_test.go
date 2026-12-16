package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestEventProjection(t *testing.T) {
	for _, tc := range []struct{ action, detail, want string }{
		{"user.updated", "role=admin, email changed", "user.adminGranted"},
		{"auth.2faPolicy", "false", "auth.policyDisabled"},
		{"run.failed", "sensitive", "run.failed"},
		{"secret.access", "sensitive", "secret.access"},
	} {
		b := auditJSON(&model.Activity{Action: tc.action, Target: "sensitive", Detail: tc.detail, Correlation: "req_abc", Actor: "alice\nsecond"})
		var fields map[string]string
		if bytes.Contains(b, []byte("sensitive")) || bytes.Contains(b, []byte("\n")) || json.Unmarshal(b, &fields) != nil || fields["event"] != tc.want || fields["category"] == "" || fields["correlation_id"] != "req_abc" {
			t.Fatal(tc.action)
		}
	}
}

func TestMonitoringAccess(t *testing.T) {
	s := &Server{}
	for _, token := range []string{"", "wrong"} {
		s.cfg.MetricsToken = token
		r := httptest.NewRequest("GET", "/metrics/zabbix", nil)
		w := httptest.NewRecorder()
		s.zabbix(w, r)
		if w.Code != 401 {
			t.Fatal(w.Code)
		}
	}
	for _, path := range []string{"/api/settings/monitoring", "/api/settings/monitoring/test"} {
		if !sensitive("POST", path) {
			t.Fatal(path)
		}
	}
}

func TestLogDestinations(t *testing.T) {
	t.Setenv("SYSLOG_DESTINATIONS", "receiver:514, relay:5514")
	if !allowedSyslog("relay:5514") || allowedSyslog("other:514") || allowedSyslog("relay:5515") {
		t.Fatal("destination check")
	}
	t.Setenv("LOG_HTTP_DESTINATIONS", "https://logs.example/write,http://insecure.example,https://logs.example/?key=sensitive")
	if !allowedLogURL("https://logs.example/write") || allowedLogURL("http://insecure.example") || allowedLogURL("https://logs.example/?key=sensitive") || allowedLogURL("https://logs.example/other") {
		t.Fatal("collector restriction")
	}
}
