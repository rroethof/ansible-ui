package api

import (
	"net/http"
	"strconv"
	"syscall"
)

func (s *Server) maintenance(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodPut {
		var in struct {
			Paused *bool `json:"paused"`
		}
		if decodeJSON(r, &in) != nil || in.Paused == nil {
			writeErr(w, 400, "paused is required")
			return
		}
		val := strconv.FormatBool(*in.Paused)
		if err := s.store.SetSetting(ctx, "maintenance", val); err != nil {
			writeErr(w, 500, "Could not update maintenance mode")
			return
		}
		s.recordActivity(ctx, s.actor(ctx), "maintenance.updated", "paused="+val, "")
		if !*in.Paused {
			s.nudgeDrainer()
		}
		writeJSON(w, 200, in)
		return
	}
	// The global switch only needs the flag. Avoid scanning runs on each poll.
	if r.URL.RawQuery == "" {
		v, ok, err := s.store.GetSetting(ctx, "maintenance")
		if err != nil || !ok || (v != "true" && v != "false") {
			writeErr(w, 500, "Maintenance status unavailable")
			return
		}
		writeJSON(w, 200, map[string]bool{"paused": v == "true"})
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
