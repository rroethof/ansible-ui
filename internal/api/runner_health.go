package api

import (
	"context"
	"encoding/json"
	"github.com/rroethof/ansible-ui/internal/model"
	"io"
	"net/http"
	"slices"
	"time"
)

// Only probe the operator-configured address. Remote agents push their own samples.
func (s *Server) probeBuiltin(ctx context.Context) {
	client := http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for ctx.Err() == nil {
		req, err := http.NewRequestWithContext(ctx, "GET", runnerHTTPBase(s.cfg.RunnerURL)+"/v1/health", nil)
		if err != nil {
			return
		}
		resp, err := client.Do(req)
		if err == nil {
			var h model.RunnerHealth
			if resp.StatusCode == 200 && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&h) == nil {
				if err := s.store.ProbeBuiltin(ctx, s.cfg.RunnerURL, h); err != nil {
					s.log.Warn("Runner probe failed", "err", err)
				}
			}
			resp.Body.Close()
		}
		sleepCtx(ctx, 10*time.Second)
	}
}

func (s *Server) drainRunner(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Draining *bool `json:"draining"`
	}
	if decodeJSON(r, &in) != nil || in.Draining == nil {
		writeErr(w, 400, "draining required")
		return
	}
	id := r.PathValue("id")
	if err := s.store.DrainRunner(r.Context(), id, *in.Draining); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	action := "runner.drained"
	if !*in.Draining {
		action = "runner.resumed"
		s.nudgeDrainer()
	}
	s.recordActivity(r.Context(), s.actor(r.Context()), action, id, "")
	s.events.Publish(map[string]any{"type": "runners"})
	w.WriteHeader(204)
}

func (s *Server) waitReason(ctx context.Context, id string) string {
	const unknown = "Waiting for dispatch status"
	v, ok, err := s.store.GetSetting(ctx, "maintenance")
	if err != nil || !ok {
		return unknown
	}
	if v != "false" {
		return "Dispatch paused for maintenance"
	}
	env, err := s.loadEnvelope(ctx, id)
	if err != nil {
		return unknown
	}
	list, err := s.store.ListRunners(ctx)
	if err != nil {
		return unknown
	}
	load, err := s.store.CountActiveRunsByRunner(ctx)
	if err != nil {
		return unknown
	}
	tag := env.Tag
	if tag == "" {
		tag = "default"
	}
	reason := "No online runner for the required tag"
	busy := false
	for _, rn := range list {
		if !slices.Contains(rn.Tags, tag) || (!env.GitBacked && (!rn.Builtin || rn.URL != s.cfg.RunnerURL)) {
			continue
		}
		if rn.Draining {
			reason = "Matching runner draining"
			continue
		}
		if runnerStatus(rn) != "online" {
			continue
		}
		if rn.MaxConcurrent > 0 && load[rn.ID] >= rn.MaxConcurrent {
			busy = true
			continue
		}
		return "Waiting for dispatch or schedule overlap check"
	}
	if busy {
		return "All available matching runners at capacity"
	}
	return reason
}
