package api

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Only identical host sets from a single complete recap qualify for recovery.
func incidentCoverage(output []byte, stats model.RunStats, status string) string {
	if stats.Hosts == 0 || len(output) > 8<<20 {
		return ""
	}
	if status == model.StatusSuccess && (stats.Failed+stats.Unreachable+stats.Rescued+stats.Ignored != 0) {
		return ""
	}
	if status == model.StatusFailed && stats.Failed+stats.Unreachable == 0 {
		return ""
	}
	// Reject malformed or unsupported host rows even when their counters
	// were not included by the aggregate parser.
	text := ansiRe.ReplaceAllString(string(output), "")
	headers := recapHeader.FindAllStringIndex(text, 2)
	if len(headers) != 1 {
		return ""
	}
	for _, line := range strings.Split(text[headers[0][1]:], "\n") {
		line = strings.TrimSpace(line)
		if (strings.Contains(line, "ok=") || strings.Contains(line, "failed=")) && !finalRow.MatchString(line) {
			return ""
		}
	}
	hosts, _ := dailyRecap(output)
	if len(hosts) != stats.Hosts {
		return ""
	}
	names := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h.Host == "all" || h.Host == "ungrouped" || !hostPattern.MatchString(h.Host) || (status == model.StatusSuccess && h.OK == 0) {
			return ""
		}
		names = append(names, h.Host)
	}
	slices.Sort(names)
	hash := sha256.Sum256([]byte(strings.Join(names, "\n")))
	return hex.EncodeToString(hash[:])
}

func (s *Server) incidents(w http.ResponseWriter, r *http.Request) {
	if !dailyAccess(w, r) {
		return
	}
	ctx := r.Context()
	if r.Method == http.MethodGet {
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if offset < 0 {
			writeErr(w, 400, "Invalid offset")
			return
		}
		list, err := s.store.Incidents(ctx, projectScope(r), r.URL.Query().Get("closed") == "true", offset, r.URL.Query().Get("incident"))
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		for n := range list {
			list[n].CanManage = allowed(ctx, list[n].ProjectID, model.CapRun)
		}
		writeJSON(w, 200, map[string]any{"items": list[:min(20, len(list))], "more": len(list) > 20})
		return
	}
	var in struct {
		Project  string `json:"projectId"`
		Action   string `json:"action"`
		Owner    string `json:"owner"`
		Note     string `json:"note"`
		Revision int    `json:"revision"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if decodeJSON(r, &in) != nil || in.Project == "" || in.Revision < 1 || (in.Action != "acknowledge" && in.Action != "resolve") {
		writeErr(w, 400, "Invalid incident update")
		return
	}
	if scope := projectScope(r); scope != "" && scope != in.Project {
		writeErr(w, 404, "Not found")
		return
	}
	if !allowed(ctx, in.Project, model.CapView) || !allowed(ctx, in.Project, model.CapRun) {
		writeErr(w, 403, "Project operator required")
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	in.Owner = strings.TrimSpace(in.Owner)
	if len([]rune(in.Note)) > 500 || len(in.Owner) > 255 || strings.ContainsRune(in.Note+in.Owner, 0) || in.Action == "resolve" && in.Note == "" {
		writeErr(w, 400, "Use up to 500 characters. Resolution requires a reason.")
		return
	}
	err := s.store.ChangeIncident(ctx, r.PathValue("id"), in.Project, s.actor(ctx), in.Owner, in.Note, in.Action == "resolve", in.Revision)
	if errors.Is(err, store.ErrIncident) {
		writeErr(w, 409, "Refresh the incident and check the assigned operator.")
		return
	}
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.events.Publish(map[string]any{"type": "activity"})
	w.WriteHeader(http.StatusNoContent)
}
