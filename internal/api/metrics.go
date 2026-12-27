package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/version"
)

// appVersion is reported via ansibleui_build_info.
const appVersion = version.Release

// A missing secret closes both scrape endpoints, including for browser sessions.
func (s *Server) allowScrape(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "no-store")
	token := s.cfg.MetricsToken
	headers := r.Header.Values("Authorization")
	if strings.TrimSpace(token) == "" || len(headers) != 1 || subtle.ConstantTimeCompare([]byte(headers[0]), []byte("Bearer "+token)) != 1 {
		s.monitor.denied.Store(time.Now().Unix())
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeErr(w, http.StatusUnauthorized, "metrics token required")
		return false
	}
	return true
}

func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if !s.allowScrape(w, r) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	cfg, err := s.monitorConfig(ctx)
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}
	if cfg.DisablePrometheus {
		writeErr(w, 404, "disabled")
		return
	}

	byStatus, err := s.store.CountRunsByStatus(ctx)
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}
	projects, err := s.store.ListProjects(ctx)
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}
	templates, err := s.store.ListTemplates(ctx, "")
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}
	runners, err := s.store.ListRunners(ctx)
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}

	online, offline := 0, 0

	for _, rn := range runners {

		if runnerStatus(rn) == "online" {
			online++
		} else {
			offline++
		}
	}

	// Queue depth + awaiting + per-runner load all come from the runs table now
	// (HA: there is no in-memory dispatch state).
	queueDepth := byStatus[model.StatusQueued]
	awaiting := byStatus[model.StatusAwaiting]
	load, err := s.store.CountActiveRunsByRunner(ctx)
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}

	var b strings.Builder
	storageMetrics(&b, hostStorage())
	for _, r := range s.galaxySummary() {
		labels := map[string]string{"source": r.Name}
		up := 0.0
		if r.Available && time.Now().Unix()-r.Checked < 900 {
			up = 1
		}
		if r.Checked > 0 {
			line(&b, "ansibleui_galaxy_source_up", labels, up)
			line(&b, "ansibleui_galaxy_source_checked_timestamp_seconds", labels, float64(r.Checked))
			if up == 1 {
				line(&b, "ansibleui_galaxy_collections", labels, float64(r.Count))
			}
		}
		if r.SyncState != "" {
			var stale, failed float64
			if r.Stale {
				stale = 1
			}
			if r.SyncState == "failed" {
				failed = 1
			}
			line(&b, "ansibleui_galaxy_mirror_stale", labels, stale)
			line(&b, "ansibleui_galaxy_sync_failed", labels, failed)
			line(&b, "ansibleui_galaxy_fallback_timestamp_seconds", labels, float64(r.FallbackAt))
			line(&b, "ansibleui_galaxy_last_sync_timestamp_seconds", labels, float64(r.LastSync))
		}
	}
	help(&b, "ansibleui_build_info", "gauge", "Build information.")
	line(&b, "ansibleui_build_info", map[string]string{"version": appVersion}, 1)

	help(&b, "ansibleui_runs", "gauge", "Runs in history, by status.")
	for _, st := range []string{
		model.StatusSuccess, model.StatusFailed, model.StatusCanceled,
		model.StatusRunning, model.StatusPending, model.StatusQueued, model.StatusAwaiting,
	} {
		line(&b, "ansibleui_runs", map[string]string{"status": st}, float64(byStatus[st]))
	}

	help(&b, "ansibleui_runs_active", "gauge", "Runs currently running or pending dispatch.")
	line(&b, "ansibleui_runs_active", nil, float64(byStatus[model.StatusRunning]+byStatus[model.StatusPending]))
	help(&b, "ansibleui_dispatch_queue_depth", "gauge", "Launches waiting for a free runner slot.")
	line(&b, "ansibleui_dispatch_queue_depth", nil, float64(queueDepth))
	help(&b, "ansibleui_runs_awaiting_approval", "gauge", "Runs held for manual approval.")
	line(&b, "ansibleui_runs_awaiting_approval", nil, float64(awaiting))

	help(&b, "ansibleui_projects", "gauge", "Number of projects.")
	line(&b, "ansibleui_projects", nil, float64(len(projects)))
	help(&b, "ansibleui_templates", "gauge", "Number of templates.")
	line(&b, "ansibleui_templates", nil, float64(len(templates)))

	help(&b, "ansibleui_runners", "gauge", "Registered runners by online state.")
	line(&b, "ansibleui_runners", map[string]string{"state": "online"}, float64(online))
	line(&b, "ansibleui_runners", map[string]string{"state": "offline"}, float64(offline))
	help(&b, "ansibleui_runner_load", "gauge", "Jobs currently dispatched to a runner.")
	for _, rn := range runners {
		line(&b, "ansibleui_runner_load", map[string]string{"runner_id": rn.ID}, float64(load[rn.ID]))
	}

	h, err := s.store.HealthStats(ctx)
	if err != nil {
		http.Error(w, "ansibleui_database_up 0", 503)
		return
	}
	line(&b, "ansibleui_database_up", nil, 1)
	line(&b, "ansibleui_queue_oldest_seconds", nil, h.QueueAge)
	line(&b, "ansibleui_run_duration_mean_seconds_1h", nil, h.MeanDuration)
	line(&b, "ansibleui_duration_samples_1h", nil, float64(h.Samples))
	line(&b, "ansibleui_runs_failed_1h", nil, float64(h.Failed))
	line(&b, "ansibleui_schedules_overdue", nil, float64(h.Overdue))
	help(&b, "ansibleui_delivery_failures_total", "counter", "Local log delivery errors and drops since startup.")
	line(&b, "ansibleui_delivery_failures_total", nil, float64(s.monitor.failures.Load()))
	help(&b, "ansibleui_runner_draining", "gauge", "Runner excluded from new assignments.")
	help(&b, "ansibleui_runner_temp_free_bytes", "gauge", "Last observed temporary disk space.")
	help(&b, "ansibleui_runner_preparation_seconds_total", "counter", "Preparation time before successful handoff to playbook.")
	help(&b, "ansibleui_runner_prepared_total", "counter", "Preparations reaching playbook start.")
	help(&b, "ansibleui_runner_cache_total", "counter", "Galaxy cache decisions by outcome.")
	for _, r := range runners {
		labels := map[string]string{"runner_id": r.ID}
		h := r.Health
		drain := 0.0
		if r.Draining {
			drain = 1
		}
		line(&b, "ansibleui_runner_draining", labels, drain)
		if h.Ansible != "" && h.Free >= 0 {
			line(&b, "ansibleui_runner_temp_free_bytes", labels, float64(h.Free))
		}
		line(&b, "ansibleui_runner_preparation_seconds_total", labels, float64(h.PrepMS)/1000)
		line(&b, "ansibleui_runner_prepared_total", labels, float64(h.Prepared))
		for name, value := range map[string]int64{"cache_bytes": h.CacheBytes, "offline_total": h.OfflineUses, "failures_total": h.GalaxyFailures, "retries_total": h.GalaxyRetries} {
			line(&b, "ansibleui_galaxy_"+name, map[string]string{"runner_id": r.ID}, float64(value))
		}
		for outcome, n := range map[string]int64{"hit": h.Hits, "miss": h.Misses, "bypass": h.Bypass} {
			line(&b, "ansibleui_runner_cache_total", map[string]string{"runner_id": r.ID, "outcome": outcome}, float64(n))
		}
		line(&b, "ansibleui_runner_capacity", labels, float64(r.MaxConcurrent))
		online := 0.0
		if runnerStatus(r) == "online" {
			online = 1
		}
		line(&b, "ansibleui_runner_online", labels, online)
	}
	s.monitor.prometheus.Store(time.Now().Unix())
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func help(b *strings.Builder, name, typ, h string) {
	b.WriteString("# HELP " + name + " " + h + "\n# TYPE " + name + " " + typ + "\n")
}

// line writes one Prometheus sample. Label values are escaped per the exposition
// format (\\, \" and \n).
func line(b *strings.Builder, name string, labels map[string]string, v float64) {
	b.WriteString(name)
	if len(labels) > 0 {
		b.WriteByte('{')
		first := true
		for k, val := range labels {
			if !first {
				b.WriteByte(',')
			}
			first = false
			esc := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(val)
			b.WriteString(k + `="` + esc + `"`)
		}
		b.WriteByte('}')
	}
	b.WriteByte(' ')
	b.WriteString(strconv.FormatFloat(v, 'g', -1, 64))
	b.WriteByte('\n')
}
