package api

import (
	"testing"
	"time"
)

func TestCalendarDST(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)
	later := start.Add(time.Hour)
	if start.In(zone).Format("15:04 MST") != "02:30 CEST" || later.In(zone).Format("15:04 MST") != "02:30 CET" {
		t.Fatal("unexpected DST offsets")
	}
	entry := func(a, b time.Time, hosts ...string) calendarItem {
		return calendarItem{changeWindow: changeWindow{Name: "change", Start: a, End: b, Hosts: hosts}}
	}
	items := []calendarItem{entry(later, later.Add(time.Hour), "a"), entry(start, later.Add(time.Minute), "a", "b"), entry(later, later.Add(time.Hour)), entry(later.Add(time.Hour), later.Add(2*time.Hour), "a")}
	markConflicts(items)
	if !items[0].Conflict || !items[1].Conflict || !items[2].Unknown || items[2].Conflict || items[3].Conflict {
		t.Fatal(items)
	}
	p := calendarPolicy{Zone: zone.String(), Enforce: true, Windows: []changeWindow{items[0].changeWindow, items[3].changeWindow}}
	if err := p.validate(); err != nil {
		t.Fatal(err)
	}
	end, err := p.cutoff(start, nil)
	if err != nil || end == nil || !end.Equal(items[0].End) {
		t.Fatal(end, err)
	}
	if _, err = p.cutoff(*end, end); err == nil {
		t.Fatal("inclusive end")
	}
	if _, err = p.cutoff(items[3].Start, end); err == nil {
		t.Fatal("replayed in later window")
	}
	p.Excluded = []string{"2026-10-25"}
	if _, err = p.cutoff(start, nil); err == nil {
		t.Fatal("excluded day")
	}
	before := start.Add(-4 * time.Hour)
	p.Windows[0].Start = before
	end, err = p.cutoff(before, nil)
	if err != nil || end == nil || end.In(zone).Format("2006-01-02 15:04") != "2026-10-25 00:00" {
		t.Fatal(end, err)
	}
}
