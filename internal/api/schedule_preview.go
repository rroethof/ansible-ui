package api

import (
	"errors"
	"net/http"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/robfig/cron/v3"
)

func scheduleLocation(zone string) (*time.Location, error) {
	if zone == "" {
		return time.Local, nil
	}
	if zone == "Local" || len(zone) > 100 || strings.ContainsAny(zone, " \t\r\n=") {
		return nil, errors.New("invalid timezone")
	}
	return time.LoadLocation(zone)
}
func zonedCron(expr, zone string) (cron.Schedule, error) {
	if _, err := scheduleLocation(zone); err != nil {
		return nil, err
	}
	fields := strings.Fields(expr)
	if len(fields) == 6 && zone == "" && (strings.HasPrefix(fields[0], "CRON_TZ=") || strings.HasPrefix(fields[0], "TZ=")) {
		_, zone, _ = strings.Cut(fields[0], "=")
		fields = fields[1:]
		if _, err := scheduleLocation(zone); err != nil {
			return nil, err
		}
	}
	if len(fields) != 5 || strings.Contains(strings.Join(fields, " "), "=") {
		return nil, errors.New("expected five cron fields")
	}
	expr = strings.Join(fields, " ")
	if zone != "" {
		expr = "CRON_TZ=" + zone + " " + expr
	}
	return parseCron(expr)
}

type occurrence struct {
	At         string `json:"at"`
	Transition string `json:"transition,omitempty"`
}

func nextOccurrences(expr, zone string, now time.Time) ([]occurrence, error) {
	sched, err := zonedCron(expr, zone)
	if err != nil {
		return nil, err
	}
	if zone == "" {
		if first, _, ok := strings.Cut(strings.TrimSpace(expr), " "); ok {
			if k, v, ok := strings.Cut(first, "="); ok && (k == "CRON_TZ" || k == "TZ") {
				zone = v
			}
		}
	}
	loc, err := scheduleLocation(zone)
	if err != nil {
		return nil, err
	}
	out := make([]occurrence, 0, 5)
	for range 5 {
		next := sched.Next(now)
		if next.IsZero() {
			return nil, errors.New("no future occurrence")
		}
		local := next.In(loc)
		item := occurrence{At: local.Format(time.RFC3339)}
		_, before := now.In(loc).Zone()
		_, after := local.Zone()
		if before < after {
			item.Transition = "Clock forward · missing local times are skipped"
		}
		if before > after {
			item.Transition = "Clock back · repeated local times can run twice"
		}
		out = append(out, item)
		now = next
	}
	return out, nil
}
func (s *Server) schedulePreview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := nextOccurrences(q.Get("cron"), q.Get("timezone"), time.Now())
	if err != nil {
		writeErr(w, 400, "Check the five cron fields and IANA timezone")
		return
	}
	writeJSON(w, 200, out)
}
