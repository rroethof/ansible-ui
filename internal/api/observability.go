package api

import (
	"context"

	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

type monitoringState struct {
	denied, prometheus, zabbix, written, attempt, failed, syslog atomic.Int64
	failures                                                     atomic.Uint64
	busy                                                         atomic.Int32
}
type monitoringConfig struct {
	Mode              string   `json:"mode"`
	Groups            []string `json:"groups"`
	Zabbix            bool     `json:"zabbix"`
	DisablePrometheus bool     `json:"disablePrometheus"`
}

const monitorKey = "monitoring.config"

func (s *Server) monitorConfig(ctx context.Context) (monitoringConfig, error) {
	c := monitoringConfig{Mode: "off", Groups: []string{"authentication", "permissions", "secrets", "runs", "settings"}}
	raw, ok, err := s.store.GetSetting(ctx, monitorKey)
	if err == nil && ok {
		err = json.Unmarshal([]byte(raw), &c)
	}
	return c, err
}

type runnerSample struct {
	OfflineUses    int64   `json:"offlineUses"`
	GalaxyFailures int64   `json:"galaxyFailures"`
	GalaxyRetries  int64   `json:"galaxyRetries"`
	CacheBytes     int64   `json:"cacheBytes"`
	Draining       int     `json:"draining"`
	Prep           float64 `json:"preparation"`
	Hits           int64   `json:"hits"`
	Misses         int64   `json:"misses"`
	Bypass         int64   `json:"bypass"`
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Online         int     `json:"online"`
	Load           int     `json:"load"`
	Capacity       int     `json:"capacity"`
	Percent        float64 `json:"percent"`
}
type snapshot struct {
	Galaxy  []galaxyReport `json:"galaxy,omitempty"`
	Storage storageSample  `json:"storage"`
	store.HealthStats
	Version  string         `json:"version"`
	DB       int            `json:"database"`
	Queue    int            `json:"queue"`
	Failures uint64         `json:"deliveryFailures"`
	Runners  []runnerSample `json:"runners"`
	Online   int            `json:"online"`
}

func (s *Server) snapshot(ctx context.Context) snapshot {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	v := snapshot{Storage: hostStorage(), Version: appVersion, Failures: s.monitor.failures.Load(), Runners: []runnerSample{}}
	for _, r := range s.galaxySummary() {
		r.Collections = nil
		r.URL = ""
		v.Galaxy = append(v.Galaxy, r)
	}
	h, e := s.store.HealthStats(ctx)
	if e != nil {
		return v
	}
	runs, e := s.store.CountRunsByStatus(ctx)
	if e != nil {
		return v
	}
	runners, e := s.store.ListRunners(ctx)
	if e != nil {
		return v
	}
	load, e := s.store.CountActiveRunsByRunner(ctx)
	if e != nil {
		return v
	}
	v.HealthStats = h
	v.DB = 1
	v.Queue = int(runs[model.StatusQueued])
	for _, rn := range runners {
		r := runnerSample{ID: rn.ID, Name: rn.Name, Capacity: rn.MaxConcurrent, Load: int(load[rn.ID])}
		h := rn.Health
		r.Hits = h.Hits
		r.Misses = h.Misses
		r.Bypass = h.Bypass
		r.CacheBytes = h.CacheBytes
		r.GalaxyFailures = h.GalaxyFailures
		r.GalaxyRetries = h.GalaxyRetries
		r.OfflineUses = h.OfflineUses
		if h.Prepared > 0 {
			r.Prep = float64(h.PrepMS) / 1000 / float64(h.Prepared)
		}
		if rn.Draining {
			r.Draining = 1
		}
		if runnerStatus(rn) == "online" {
			r.Online = 1
			v.Online++
		}
		if r.Capacity > 0 {
			r.Percent = 100 * float64(r.Load) / float64(r.Capacity)
		}
		v.Runners = append(v.Runners, r)
	}
	return v
}

func (s *Server) readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.store.Ready(ctx) != nil {
		writeErr(w, 503, "unavailable")
		return
	}
	writeJSON(w, 200, map[string]bool{"ready": true})
}

func (s *Server) zabbix(w http.ResponseWriter, r *http.Request) {
	if !s.allowScrape(w, r) {
		return
	}
	c, err := s.monitorConfig(r.Context())
	if err != nil {
		writeJSON(w, 200, snapshot{Storage: hostStorage(), Version: appVersion, Runners: []runnerSample{}})
		return
	}
	if !c.Zabbix {
		writeErr(w, 404, "disabled")
		return
	}
	v := s.snapshot(r.Context())
	s.monitor.zabbix.Store(time.Now().Unix())
	writeJSON(w, 200, v)
}

func (s *Server) monitoring(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	c, err := s.monitorConfig(ctx)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	switch r.Method {
	case "PUT":
		var in monitoringConfig
		if decodeJSON(r, &in) != nil || !slices.Contains([]string{"off", "stdout", "syslog"}, in.Mode) || len(in.Groups) > 5 || in.Mode != "off" && len(in.Groups) == 0 {
			writeErr(w, 400, "Choose an output and at least one event category")
			return
		}
		if in.Groups == nil {
			in.Groups = []string{}
		}
		for _, g := range in.Groups {
			if !slices.Contains([]string{"authentication", "permissions", "secrets", "runs", "settings"}, g) {
				writeErr(w, 400, "Invalid category")
				return
			}
		}
		if in.Zabbix && strings.TrimSpace(s.cfg.MetricsToken) == "" {
			writeErr(w, 400, "Set METRICS_TOKEN on the API first")
			return
		}
		if in.Mode == "syslog" {
			if _, _, ok := s.auditDestination(ctx); !ok {
				writeErr(w, 400, "Enable syslog and allow its address in SYSLOG_DESTINATIONS")
				return
			}
		}
		b, _ := json.Marshal(in)
		if err = s.store.SetSetting(ctx, monitorKey, string(b)); err != nil {
			s.handleStoreErr(w, err)
			return
		}
		c = in
		s.recordActivity(ctx, "", "settings.monitoring", "monitoring", "")
	case "POST":
		var in struct {
			Kind string `json:"kind"`
		}
		if decodeJSON(r, &in) != nil {
			writeErr(w, 400, "Invalid test")
			return
		}
		switch in.Kind {
		case "wazuh", "syslog":
			mode := c.Mode
			if in.Kind == "syslog" {
				mode = "syslog"
			}
			if mode == "off" {
				writeErr(w, 400, "Enable Wazuh first")
				return
			}
			if !s.sendAudit(mode, auditJSON(&model.Activity{Action: "monitor.test", Actor: currentUser(r).Username, Result: "test"})) {
				writeErr(w, 502, "Local write failed. Check output and destination restrictions.")
				return
			}
			s.recordActivity(ctx, "", "diagnostics.test", in.Kind, "")
		case "snapshot":
			if s.snapshot(ctx).DB != 1 {
				writeErr(w, 503, "Data collection failed")
				return
			}
		default:
			writeErr(w, 400, "Unknown test")
			return
		}
	}
	m := &s.monitor
	writeJSON(w, 200, map[string]any{"config": c, "denied": m.denied.Load(), "tokenSet": strings.TrimSpace(s.cfg.MetricsToken) != "", "snapshot": s.snapshot(ctx), "prometheus": m.prometheus.Load(), "zabbix": m.zabbix.Load(), "written": m.written.Load(), "attempt": m.attempt.Load(), "failed": m.failed.Load(), "syslog": m.syslog.Load()})
}

func auditGroup(action string) string {
	switch strings.SplitN(action, ".", 2)[0] {
	case "auth":
		return "authentication"
	case "permission", "member", "role", "user", "token":
		return "permissions"
	case "secret", "secretBackend", "credential":
		return "secrets"
	case "run":
		if action == "run.secretsRevealed" {
			return "secrets"
		}
		return "runs"
	case "runner":
		if action == "runner.drained" || action == "runner.resumed" {
			return "settings"
		}
	case "maintenance", "settings", "syslog", "smtp", "monitor":
		return "settings"
	}
	return ""
}

// Export controlled fields only. Targets, delivery addresses and free text stay local.
func auditJSON(a *model.Activity) []byte {
	action := a.Action
	switch {
	case action == "auth.2faPolicy" && a.Detail == "false":
		action = "auth.policyDisabled"
	case action == "user.updated" && strings.Contains(a.Detail, "role=admin") || action == "user.created" && a.Detail == "admin":
		action = "user.adminGranted"
	}
	b, _ := json.Marshal(map[string]string{"integration": "ansible-ui", "timestamp": time.Now().UTC().Format(time.RFC3339Nano), "event": action, "category": auditGroup(action), "actor": a.Actor, "result": a.Result, "correlation_id": a.Correlation, "project_id": a.Project})
	return b
}

func (s *Server) emitAudit(a *model.Activity) {
	group := auditGroup(a.Action)
	if group == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	c, err := s.monitorConfig(ctx)
	if err != nil || c.Mode == "off" || !slices.Contains(c.Groups, group) {
		return
	}
	if s.monitor.busy.Add(1) > 32 {
		s.monitor.busy.Add(-1)
		s.deliveryFailed()
		return
	}
	b := auditJSON(a)
	go func() { defer s.monitor.busy.Add(-1); s.sendAudit(c.Mode, b) }()
}

func allowedSyslog(addr string) bool {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		return false
	}
	for _, v := range strings.Split(os.Getenv("SYSLOG_DESTINATIONS"), ",") {
		if strings.TrimSpace(v) == addr {
			return true
		}
	}
	return false
}
func (s *Server) auditDestination(ctx context.Context) (string, string, bool) {
	addr, _, _ := s.store.GetSetting(ctx, settingSyslogAddress)
	proto, _, _ := s.store.GetSetting(ctx, settingSyslogProtocol)
	return proto, addr, (proto == "tcp" || proto == "udp") && allowedSyslog(addr) && s.boolSetting(ctx, settingSyslogEnabled)
}
func (s *Server) deliveryFailed() {
	s.monitor.failures.Add(1)
	s.monitor.failed.Store(time.Now().Unix())
}
func (s *Server) sendAudit(mode string, b []byte) bool {
	s.monitor.attempt.Store(time.Now().Unix())
	ok := false
	switch mode {
	case "stdout":
		_, err := fmt.Fprintln(os.Stdout, string(b))
		ok = err == nil
	case "syslog":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		proto, addr, allowed := s.auditDestination(ctx)
		if allowed {
			conn, err := (&net.Dialer{}).DialContext(ctx, proto, addr)
			if err == nil {
				defer conn.Close()
				_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
				_, err = fmt.Fprintf(conn, "<134>%s ansible-ui ansible-ui: %s\n", time.Now().Format(time.Stamp), b)
				ok = err == nil
			}
		}
	}
	if !ok {
		s.deliveryFailed()
		return false
	}
	s.monitor.written.Store(time.Now().Unix())
	return true
}
