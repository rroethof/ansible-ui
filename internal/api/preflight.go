package api

import (
	"net/http"
	"regexp"
	"syscall"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

var stableVersion = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type preflightRunner struct {
	Name          string `json:"name"`
	Online        bool   `json:"online"`
	Version       string `json:"version"`
	Compatibility string `json:"compatibility"`
	Free          *int64 `json:"freeBytes"`
}

func runnerReport(r *model.Runner, now time.Time) preflightRunner {
	out := preflightRunner{Name: r.Name, Compatibility: "unknown"}
	if r.LastSeenAt == nil || now.Sub(*r.LastSeenAt) > model.RunnerOnlineWindow {
		return out
	}
	out.Online = true
	out.Version = r.Health.Version
	if out.Version == "" && !r.Builtin {
		out.Version = r.Version
	}
	if stableVersion.MatchString(out.Version) {
		out.Compatibility = "mismatch"
		if out.Version == appVersion {
			out.Compatibility = "match"
		}
	}
	if r.Health.Free >= 0 && (r.Health.Version != "" || r.Health.Free > 0) {
		out.Free = &r.Health.Free
	}
	return out
}

func (s *Server) preflight(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	ctx := r.Context()
	now := time.Now().UTC()
	var dataFree *uint64
	var fs syscall.Statfs_t
	if syscall.Statfs(s.cfg.DataDir, &fs) == nil && fs.Bsize > 0 {
		free := uint64(fs.Bavail) * uint64(fs.Bsize)
		dataFree = &free
	}
	var fleet []preflightRunner
	if runners, err := s.store.ListRunners(ctx); err == nil {
		fleet = make([]preflightRunner, 0, len(runners))
		for _, runner := range runners {
			fleet = append(fleet, runnerReport(runner, now))
		}
	}
	// Each unavailable section stays null. An empty list means the query succeeded.
	work, _ := s.store.UpgradeWork(ctx)
	schedules, err := s.store.UpgradeSchedules(ctx)
	if err != nil {
		schedules = nil
	}
	checks, err := s.store.RecoveryChecks(ctx)
	if err != nil {
		checks = nil
	}
	writeJSON(w, 200, map[string]any{"storage": hostStorage(), "asOf": now, "apiVersion": appVersion, "dataFreeBytes": dataFree, "runners": fleet, "work": work, "schedules": schedules, "checks": checks})
}

func validCheck(c store.RecoveryCheck, now time.Time) bool {
	return (c.Kind == "checksum" || c.Kind == "backup" || c.Kind == "restore") && (c.Outcome == "passed" || c.Outcome == "failed") && len(c.Version) <= 32 && stableVersion.MatchString(c.Version) && !c.Observed.IsZero() && !c.Observed.After(now)
}

func (s *Server) recordRecovery(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if !browserUser(r) {
		writeErr(w, 403, "Sign in to record recovery results")
		return
	}
	var input struct {
		Kind, Version, Outcome string
		Observed               time.Time `json:"observedAt"`
	}
	if decodeJSON(r, &input) != nil {
		writeErr(w, 400, "Invalid recovery record")
		return
	}
	c := store.RecoveryCheck{Kind: input.Kind, Version: input.Version, Outcome: input.Outcome, Observed: input.Observed.UTC(), Actor: currentUser(r).Username}
	if !validCheck(c, time.Now()) {
		writeErr(w, 400, "Provide a completed check, its time, result and version (vX.Y.Z)")
		return
	}
	if err := s.store.RecordRecovery(r.Context(), &c); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), c.Actor, "recovery."+c.Kind, c.Version, c.Outcome+" "+c.Observed.Format(time.RFC3339))
	writeJSON(w, 201, c)
}
