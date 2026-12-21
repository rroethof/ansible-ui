package api

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

func dailyAccess(w http.ResponseWriter, r *http.Request) bool {
	w.Header().Set("Cache-Control", "private, no-store")
	if currentUser(r) == nil || scopedToken(r.Context()) {
		writeErr(w, 403, "User access required")
		return false
	}
	return true
}

func (s *Server) dailyTemplates(w http.ResponseWriter, r *http.Request) {
	if !dailyAccess(w, r) {
		return
	}
	u := currentUser(r)
	if r.Method == http.MethodPut {
		var in struct {
			Pinned *bool `json:"pinned"`
		}
		if decodeJSON(r, &in) != nil || in.Pinned == nil {
			writeErr(w, 400, "Choose whether to pin the task")
			return
		}
		if err := s.store.PinTask(r.Context(), u.ID, r.PathValue("id"), *in.Pinned); err != nil {
			s.handleStoreErr(w, err)
			return
		}
		writeJSON(w, 200, in)
		return
	}
	list, err := s.store.Shortcuts(r.Context(), u)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, list)
}

type taskRef struct {
	Number int `json:"number"`
	Line   int `json:"line"`
}
type hostResult struct {
	Host        string   `json:"host"`
	Changed     int      `json:"changed"`
	Failed      int      `json:"failed"`
	Unreachable int      `json:"unreachable"`
	Skipped     int      `json:"skipped"`
	OK          int      `json:"ok"`
	Line        int      `json:"line"`
	Failure     *taskRef `json:"failure,omitempty"`
}

var taskHeader = regexp.MustCompile(`^(?:TASK|RUNNING HANDLER) \[.*\] \*+\s*$`)
var taskOutcome = regexp.MustCompile(`^(changed|fatal|failed): \[([a-zA-Z0-9_][a-zA-Z0-9_.-]*)(?: -> [^\]]+)?\]`)
var hostPattern = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,254}$`)

// Only emit counters and positions. Even task titles may contain rendered secrets.
func dailyRecap(raw []byte) ([]hostResult, []taskRef) {
	if len(raw) == 0 || len(raw) > 8<<20 {
		return nil, nil
	}
	text := ansiRe.ReplaceAllString(string(raw), "")
	if len(recapHeader.FindAllStringIndex(text, 2)) != 1 {
		return nil, nil
	}
	var hosts []hostResult
	changes := []taskRef{}
	failed := map[string]taskRef{}
	seen := map[string]bool{}
	var task taskRef
	recap := false
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if recapHeader.MatchString(line) {
			recap = true
			continue
		}
		if recap {
			m := finalRow.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			h := m[1]
			if seen[h] || len(hosts) >= 10000 {
				return nil, nil
			}
			seen[h] = true
			count := func(n int) int { v, _ := strconv.Atoi(m[n]); return v }
			result := hostResult{Host: h, OK: count(2), Changed: count(3), Unreachable: count(4), Failed: count(5), Skipped: count(6), Line: i + 1}
			if ref, ok := failed[h]; ok && (result.Failed+result.Unreachable) > 0 {
				result.Failure = &ref
			}
			hosts = append(hosts, result)
			continue
		}
		if taskHeader.MatchString(line) {
			task = taskRef{Number: task.Number + 1, Line: i + 1}
			continue
		}
		if task.Number == 0 {
			continue
		}
		m := taskOutcome.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if m[1] == "changed" {
			if len(changes) == 0 || changes[len(changes)-1] != task {
				changes = append(changes, task)
			}
		} else {
			failed[m[2]] = task
		}
	}
	if len(hosts) == 0 {
		return nil, nil
	}
	return hosts, changes
}

type historyRow struct {
	Incident string `json:"incident,omitempty"`
	hostResult
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	Project     string    `json:"project"`
	InventoryID string    `json:"inventoryId"`
	Inventory   string    `json:"inventory"`
	At          time.Time `json:"at"`
}

func (s *Server) hostHistory(w http.ResponseWriter, r *http.Request) {
	if !dailyAccess(w, r) {
		return
	}
	q := r.URL.Query()
	offset, _ := strconv.Atoi(q.Get("offset"))
	host := strings.TrimSpace(q.Get("host"))
	if offset < 0 || offset > 10000000 || host != "" && !hostPattern.MatchString(host) {
		writeErr(w, 400, "Enter an exact inventory hostname")
		return
	}
	project, inventory := projectScope(r), q.Get("inventoryId")
	if id := q.Get("projectId"); id != "" {
		if project != "" && id != project {
			writeErr(w, 403, "Select the linked project first")
			return
		}
		project = id
	}
	if project != "" && !allowed(r.Context(), project, model.CapView) {
		writeErr(w, 403, "Project unavailable")
		return
	}
	events := []store.HostMembership{}
	if host != "" {
		var e error
		events, e = s.store.HostMemberships(r.Context(), project, inventory, host)
		if e != nil {
			s.handleStoreErr(w, e)
			return
		}
	}
	items := []historyRow{}
	scanned, gaps := 0, 0
	truncated := false
	pruned, err := s.store.Observations(r.Context(), project, host, inventory, offset, func(o store.Observation) {
		scanned++
		if scanned > 25 {
			return
		}
		hosts, _ := dailyRecap(o.Output)
		if hosts == nil || o.Status == "canceled" || incidentCoverage(o.Output, parseRecap(o.Output), o.Status) == "" {
			gaps++
			return
		}
		for _, h := range hosts {
			if host != "" && h.Host != host {
				continue
			}
			if len(items) >= 1500 {
				truncated = true
				break
			}
			incident := ""
			if h.Failed+h.Unreachable > 0 {
				incident = o.Incident
			}
			items = append(items, historyRow{incident, h, o.ID, o.ProjectID, o.Project, o.InventoryID, o.Inventory, o.At})
		}
	})
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"membership": events, "items": items, "more": scanned > 25, "pruned": pruned, "gaps": gaps, "truncated": truncated, "retentionDays": s.retentionDays(r.Context(), settingRetentionRuns)})
}

var safeLimit = regexp.MustCompile(`^[a-zA-Z0-9_.*,:!&?\[\]-]{1,250}$`)

func comparison(run *model.Run, output []byte) map[string]any {
	hosts, changes := dailyRecap(output)
	if len(changes) == 0 {
		for _, h := range hosts {
			if h.Changed > 0 {
				changes = nil
				break
			}
		}
	}
	var duration any
	if run.StartedAt != nil && run.FinishedAt != nil {
		duration = run.FinishedAt.Sub(*run.StartedAt).Milliseconds()
	}
	limit := run.Limit
	if limit != "" && !safeLimit.MatchString(limit) {
		limit = "[redacted]"
	}
	inventory := ""
	if run.Source != nil {
		inventory = run.Source.InventoryID
	}
	commit := run.Commit
	if commit != "" && !revisionPattern.MatchString(commit) {
		commit = "[redacted]"
	}
	return map[string]any{"id": run.ID, "revision": commit, "inventory": run.InventoryName, "inventoryId": inventory, "limit": limit, "duration": duration, "changes": changes, "status": run.Status, "at": run.CreatedAt}
}

var revisionPattern = regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`)

func (s *Server) compareRuns(w http.ResponseWriter, r *http.Request) {
	if !dailyAccess(w, r) {
		return
	}
	ctx := r.Context()
	a, err := s.store.GetRun(ctx, r.PathValue("id"))
	if err != nil || a.TemplateID == nil || a.FinishedAt == nil || !allowed(ctx, a.ProjectID, model.CapView) {
		writeErr(w, 404, "Completed template run unavailable")
		return
	}
	other := r.URL.Query().Get("other")
	if other == "" {
		list, err := s.store.Candidates(ctx, a)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		writeJSON(w, 200, list)
		return
	}
	b, err := s.store.GetRun(ctx, other)
	if err != nil || a.ID == b.ID || b.ProjectID != a.ProjectID || b.FinishedAt == nil || b.TemplateID == nil || *b.TemplateID != *a.TemplateID || !allowed(ctx, b.ProjectID, model.CapView) {
		writeErr(w, 404, "Choose another retained run of this template")
		return
	}
	pair := []map[string]any{}
	for _, run := range []*model.Run{a, b} {
		output, err := s.store.ComparisonOutput(ctx, run.ID)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		pair = append(pair, comparison(run, output))
	}
	writeJSON(w, 200, pair)
}
