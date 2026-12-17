package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
)

func TestResumePolicy(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	p := &model.Project{Name: "Ops", Slug: "ops"}
	check(s.CreateProject(ctx, p))
	check(s.UpsertRunner(ctx, &model.Runner{ID: "runner", URL: "ws://test"}))
	tpl := &model.Template{Name: "check", ProjectID: p.ID, Playbook: "check.yml"}
	check(s.CreateTemplate(ctx, tpl))
	sc := &model.Schedule{TemplateID: tpl.ID, Name: "Monday", Cron: "0 2 * * 1", Timezone: "Europe/Amsterdam", Overlap: "latest"}
	check(s.CreateSchedule(ctx, sc))
	check(s.SetDispatch(ctx, DispatchStatus{Paused: true, Reason: "work"}))
	job := func(c context.Context, status string) string {
		r := &model.Run{ProjectID: p.ID, Status: status}
		check(s.CreateRunWithEnvelope(c, r, []byte("encrypted")))
		return r.ID
	}
	scheduled := WithSchedule(ctx, sc.ID)
	a := job(scheduled, "queued")
	b := job(scheduled, "queued")
	manual := job(ctx, "queued")
	approval := job(scheduled, "awaiting")
	check(s.migrate(ctx))
	d, err := s.DispatchStatus(ctx)
	check(err)
	if !d.Paused || d.Reason != "work" {
		t.Fatal(d)
	}
	ids, err := s.Overlap(ctx, sc.ID)
	check(err)
	if len(ids) != 3 {
		t.Fatal(ids)
	}
	q, err := s.ResumeQueue(ctx)
	check(err)
	if len(q) != 4 {
		t.Fatal(q)
	}
	check(s.SkipOccurrence(ctx, sc.ID, a))
	got, err := s.GetSchedule(ctx, sc.ID)
	check(err)
	if got.BlockedBy != a || got.Overlap != "latest" || got.Timezone != sc.Timezone {
		t.Fatal(got)
	}
	check(s.CancelWaiting(ctx, a, sc.ID, "scheduler", "Replaced by "+b))
	if s.CancelWaiting(ctx, manual, sc.ID, "scheduler", "wrong") == nil {
		t.Fatal("manual replaced")
	}
	if s.CancelWaiting(ctx, approval, "", "admin", "wrong") == nil {
		t.Fatal("approval canceled")
	}
	check(s.CancelWaiting(ctx, manual, "", "admin", "stale window"))
	var reason string
	check(s.pool.QueryRow(ctx, "SELECT detail FROM activity WHERE target=$1", manual).Scan(&reason))
	if reason != "stale window" {
		t.Fatal(reason)
	}
	blob, err := s.GetRunEnvelope(ctx, manual)
	check(err)
	if len(blob) != 0 {
		t.Fatal("envelope retained")
	}
	check(s.SetDispatch(ctx, DispatchStatus{}))
	if s.CancelWaiting(ctx, b, "", "admin", "late") == nil {
		t.Fatal("canceled after resume")
	}
	ok, err := s.ClaimQueuedRun(ctx, b, "runner")
	check(err)
	if !ok {
		t.Fatal("not claimed")
	}
	next := job(scheduled, "queued")
	ok, err = s.ClaimQueuedRun(ctx, next, "runner")
	check(err)
	if ok {
		t.Fatal("overlap")
	}
}
