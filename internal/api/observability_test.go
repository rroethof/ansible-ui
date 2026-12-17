package api

import (
	"bytes"
	"encoding/json"
	"net/http"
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
		{"runner.drained", "sensitive", "runner.drained"},
		{"runner.resumed", "sensitive", "runner.resumed"},
		{"maintenance.updated", "sensitive", "maintenance.updated"},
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

func TestScrapeProtection(t *testing.T) {
	s := &Server{}
	for _, token := range []string{"", " ", "configured"} {
		s.cfg.MetricsToken = token
		for path, handler := range map[string]http.HandlerFunc{"/metrics": s.handleMetrics, "/metrics/zabbix": s.zabbix} {
			for _, header := range []string{"", "Bearer ", "Bearer wrong", "Basic configured"} {
				r := httptest.NewRequest("GET", path+"?token=configured", nil)
				r.Header.Set("Authorization", header)
				w := httptest.NewRecorder()
				handler(w, r)
				if w.Code != 401 || w.Header().Get("Cache-Control") != "no-store" || bytes.Contains(w.Body.Bytes(), []byte("configured")) {
					t.Fatalf("%s: %d", path, w.Code)
				}
			}
		}
	}
	r := httptest.NewRequest("GET", "/metrics", nil)
	r.Header.Set("Authorization", "Bearer configured")
	if !s.allowScrape(httptest.NewRecorder(), r) {
		t.Fatal("valid token rejected")
	}
	r.Header.Add("Authorization", "Bearer wrong")
	if s.allowScrape(httptest.NewRecorder(), r) {
		t.Fatal("duplicate authorization accepted")
	}
}
