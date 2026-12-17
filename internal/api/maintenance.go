package api

import (
	"github.com/rroethof/ansible-ui/internal/store"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func (s *Server) maintenance(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodPut {
		var in struct {
			Reason, Until string
			Paused        *bool `json:"paused"`
		}
		if decodeJSON(r, &in) != nil || in.Paused == nil {
			writeErr(w, 400, "paused is required")
			return
		}
		val := strconv.FormatBool(*in.Paused)
		in.Reason = strings.TrimSpace(in.Reason)
		if !*in.Paused {
			in.Reason = ""
			in.Until = ""
		}
		if len(in.Reason) > 500 {
			writeErr(w, 400, "Reason too long")
			return
		}
		if in.Until != "" {
			at, err := time.Parse(time.RFC3339, in.Until)
			if err != nil || !at.After(time.Now()) {
				writeErr(w, 400, "Expected end must be in the future")
				return
			}
		}
		d := store.DispatchStatus{Paused: *in.Paused, Reason: in.Reason, Until: in.Until}
		if err := s.store.SetDispatch(ctx, d); err != nil {
			writeErr(w, 500, "Could not update maintenance mode")
			return
		}
		s.recordActivity(ctx, s.actor(ctx), "maintenance.updated", "paused="+val, "")
		if !*in.Paused {
			s.nudgeDrainer()
		}
		writeJSON(w, 200, d)
		return
	}
	// The global switch only needs the flag. Avoid scanning runs on each poll.
	if r.URL.RawQuery == "" {
		s.maintenanceStatus(w, r)
		return
	}
	runs, e1 := strconv.Atoi(r.URL.Query().Get("runsDays"))
	audit, e2 := strconv.Atoi(r.URL.Query().Get("auditDays"))
	if e1 != nil || e2 != nil || runs < 0 || runs > 36500 || audit < 0 || audit > 36500 {
		writeErr(w, 400, "Choose 0–36500 days")
		return
	}
	m, err := s.store.Preview(ctx, runs, audit)
	if err != nil {
		writeErr(w, 500, "Could not preview retention")
		return
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(s.cfg.DataDir, &fs) == nil {
		free := uint64(fs.Bavail) * uint64(fs.Bsize)
		m.Free = &free
	}
	writeJSON(w, 200, m)
}

func (s *Server) maintenanceStatus(w http.ResponseWriter, r *http.Request) {
	d, err := s.store.DispatchStatus(r.Context())
	if err != nil {
		writeErr(w, 500, "Maintenance status unavailable")
		return
	}
	writeJSON(w, 200, d)
}
func (s *Server) maintenanceQueue(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodGet {
		items, err := s.store.ResumeQueue(ctx)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		writeJSON(w, 200, items)
		return
	}
	var in struct{ ID, Reason string }
	if decodeJSON(r, &in) != nil || in.ID == "" || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 500 {
		writeErr(w, 400, "Run ID and audit reason required")
		return
	}
	if err := s.store.CancelWaiting(ctx, in.ID, "", s.actor(ctx), strings.TrimSpace(in.Reason)); err != nil {
		if err == store.ErrQueueChanged {
			writeErr(w, 409, "Run no longer eligible for cancellation")
			return
		}
		s.handleStoreErr(w, err)
		return
	}
	if meta, ok := ctx.Value(auditKey{}).(*auditContext); ok {
		meta.recorded = true
	}
	s.events.Publish(map[string]any{"type": "activity"})
	s.events.Publish(map[string]any{"type": "run.updated", "id": in.ID})
	writeJSON(w, 200, map[string]bool{"canceled": true})
}
