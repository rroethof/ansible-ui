package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type changeWindow struct {
	Name  string    `json:"name"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Hosts []string  `json:"hosts"`
}
type calendarPolicy struct {
	Zone     string         `json:"zone"`
	Enforce  bool           `json:"enforce"`
	Excluded []string       `json:"excluded"`
	Windows  []changeWindow `json:"windows"`
}
type calendarItem struct {
	Blocked string `json:"blocked,omitempty"`
	changeWindow
	Kind     string `json:"kind"`
	Conflict bool   `json:"conflict"`
	Unknown  bool   `json:"unknown"`
}

func (p calendarPolicy) validate() error {
	if p.Zone == "" || p.Zone == "Local" {
		return fmt.Errorf("Choose an IANA time zone")
	}
	if _, err := time.LoadLocation(p.Zone); err != nil {
		return fmt.Errorf("Invalid time zone")
	}
	if len(p.Windows) > 100 || len(p.Excluded) > 366 {
		return fmt.Errorf("Maximum 100 windows and 366 excluded dates")
	}
	for _, d := range p.Excluded {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return fmt.Errorf("Use YYYY-MM-DD for excluded dates")
		}
	}
	for _, w := range p.Windows {
		if strings.TrimSpace(w.Name) == "" || len(w.Name) > 120 || w.Start.IsZero() || !w.Start.Before(w.End) || len(w.Hosts) > 1000 {
			return fmt.Errorf("Each window needs a name, increasing times and at most 1000 host aliases")
		}
		for _, h := range w.Hosts {
			if !hostPattern.MatchString(h) || h == "all" {
				return fmt.Errorf("Use individual host aliases or leave hosts empty")
			}
		}
	}
	return nil
}
func (s *Server) calendarPolicy(ctx context.Context, id string) (calendarPolicy, error) {
	p := calendarPolicy{Zone: "UTC", Windows: []changeWindow{}, Excluded: []string{}}
	raw, ok, err := s.store.GetSetting(ctx, "calendar."+id)
	if err != nil || !ok {
		return p, err
	}
	if err = json.Unmarshal([]byte(raw), &p); err != nil {
		return p, err
	}
	return p, p.validate()
}
func (p calendarPolicy) cutoff(now time.Time, prior *time.Time) (*time.Time, error) {
	if prior != nil && !now.Before(*prior) {
		return nil, errNotReady("Original maintenance window closed. Request a new run.")
	}
	if !p.Enforce {
		return prior, nil
	}
	zone, err := time.LoadLocation(p.Zone)
	if err != nil {
		return nil, errNotReady("Maintenance time zone unavailable")
	}
	local := now.In(zone)
	if slices.Contains(p.Excluded, local.Format(time.DateOnly)) {
		return nil, errNotReady("Maintenance excluded today in " + p.Zone)
	}
	var end time.Time
	for _, w := range p.Windows {
		if !now.Before(w.Start) && now.Before(w.End) && end.Before(w.End) {
			end = w.End
		}
	}
	if end.IsZero() {
		return nil, errNotReady("Outside project maintenance windows. Check Schedules in " + p.Zone)
	}
	for _, d := range p.Excluded {
		t, e := time.ParseInLocation(time.DateOnly, d, zone)
		if e == nil && t.After(now) && t.Before(end) {
			end = t
		}
	}
	if prior != nil && prior.Before(end) {
		return prior, nil
	}
	return &end, nil
}
func (s *Server) windowDeadline(ctx context.Context, id string, prior *time.Time) (*time.Time, error) {
	p, e := s.calendarPolicy(ctx, id)
	if e != nil {
		return nil, errNotReady("Cannot verify project maintenance window")
	}
	return p.cutoff(time.Now(), prior)
}
func markConflicts(items []calendarItem) {
	slices.SortStableFunc(items, func(a, b calendarItem) int { return a.Start.Compare(b.Start) })
	last := map[string]int{}
	for i, v := range items {
		items[i].Unknown = len(v.Hosts) == 0
		for _, h := range v.Hosts {
			j, ok := last[h]
			if ok && j != i && v.Start.Before(items[j].End) {
				items[i].Conflict = true
				items[j].Conflict = true
			}
			if !ok || items[j].End.Before(v.End) {
				last[h] = i
			}
		}
	}
}
func (s *Server) projectCalendar(w http.ResponseWriter, r *http.Request) {
	id, ctx := r.PathValue("id"), r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if _, e := s.store.GetProject(ctx, id); e != nil {
		s.handleStoreErr(w, e)
		return
	}
	if r.Method == "PUT" {
		var p calendarPolicy
		if decodeJSON(r, &p) != nil {
			writeErr(w, 400, "Invalid calendar")
			return
		}
		if e := p.validate(); e != nil {
			writeErr(w, 400, e.Error())
			return
		}
		data, _ := json.Marshal(p)
		if e := s.store.SetSetting(ctx, "calendar."+id, string(data)); e != nil {
			s.handleStoreErr(w, e)
			return
		}
		s.recordActivity(ctx, "", "calendar.updated", id, fmt.Sprintf("enforced=%t windows=%d excluded=%d", p.Enforce, len(p.Windows), len(p.Excluded)))
		writeJSON(w, 200, p)
		return
	}
	p, e := s.calendarPolicy(ctx, id)
	if e != nil {
		s.handleStoreErr(w, e)
		return
	}
	items := []calendarItem{}
	now := time.Now()
	for _, v := range p.Windows {
		if v.End.After(now) {
			items = append(items, calendarItem{changeWindow: v, Kind: "Maintenance"})
		}
	}
	scs, e := s.store.ListSchedules(ctx, "")
	if e != nil {
		s.handleStoreErr(w, e)
		return
	}
	for _, sc := range scs {
		if sc.ProjectID == id && sc.Active && sc.NextRunAt != nil {
			items = append(items, calendarItem{changeWindow: changeWindow{Name: sc.Name, Start: *sc.NextRunAt, End: *sc.NextRunAt}, Kind: "Next run"})
		}
	}
	runs, e := s.store.CalendarRuns(ctx, id)
	if e != nil {
		s.handleStoreErr(w, e)
		return
	}
	for _, run := range runs {
		for _, step := range run.Steps {
			if b := step.Batch; b != nil && step.Status == "pending" && b.Deadline.After(now) {
				items = append(items, calendarItem{changeWindow: changeWindow{Name: run.Name + " · " + step.Name, Start: now, End: b.Deadline, Hosts: b.Hosts}, Kind: "Paused"})
				break
			}
		}
	}
	for i, v := range items {
		if v.Kind == "Next run" {
			if _, err := p.cutoff(v.Start, nil); err != nil {
				items[i].Blocked = err.Error()
			}
		}
	}
	markConflicts(items)
	writeJSON(w, 200, map[string]any{"policy": p, "items": items, "manage": allowed(ctx, id, "manage")})
}
