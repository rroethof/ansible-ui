package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
)

func TestIncidentLifecycle(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	p := &model.Project{Name: "Lab", Slug: "lab"}
	check(s.CreateProject(ctx, p))
	u := &model.User{Username: "operator"}
	check(s.CreateUser(ctx, u, "unused"))
	check(s.SetProjectMember(ctx, p.ID, u.ID, model.ProjectRoleEditor))
	tpl := &model.Template{Name: "task", ProjectID: p.ID, Playbook: "a.yml"}
	check(s.CreateTemplate(ctx, tpl))
	schedule := WithSchedule(ctx, "schedule_1")
	run := func(c context.Context, inv, limit, status, coverage string) string {
		r := &model.Run{TemplateID: &tpl.ID, Name: "test", ProjectID: p.ID, Limit: limit, Source: &model.LaunchSource{InventoryID: inv}}
		check(s.CreateRun(c, r))
		check(s.MarkRunning(ctx, r.ID, nil))
		for range 2 {
			check(s.FinishObserved(ctx, r.ID, status, 0, model.RunStats{}, nil, nil, coverage))
		}
		return r.ID
	}
	list := func(closed bool, n int) []Incident {
		t.Helper()
		v, e := s.Incidents(ctx, p.ID, closed, 0, "")
		check(e)
		if len(v) != n {
			t.Fatalf("expected %d, got %+v", n, v)
		}
		return v
	}
	before := run(schedule, "east", "", "success", "all")
	first := run(schedule, "east", "", "failed", "all")
	run(schedule, "east", "", "failed", "all")
	latest := run(schedule, "east", "", "failed", "all")
	i := list(false, 1)[0]
	if i.Count != 3 || len(i.Runs) != 3 || i.Runs[2] != first || i.Latest != latest || i.Previous != before || i.Origin != "schedule" {
		t.Fatal(i)
	}
	denied := WithAccess(ctx, Access{})
	v, e := s.Incidents(denied, "", false, 0, "")
	check(e)
	if len(v) > 0 || s.ChangeIncident(denied, i.ID, p.ID, "other", "", "", false, i.Revision) == nil {
		t.Fatal("cross-project disclosure")
	}
	if s.ChangeIncident(ctx, i.ID, p.ID, "admin", "missing", "", false, i.Revision) == nil {
		t.Fatal("unknown assignee")
	}
	check(s.ChangeIncident(ctx, i.ID, p.ID, "admin", u.Username, "investigating", false, i.Revision))
	if s.ChangeIncident(ctx, i.ID, p.ID, "admin", "", "stale", true, i.Revision) == nil {
		t.Fatal("stale revision")
	}
	run(schedule, "west", "", "success", "all")
	run(ctx, "east", "", "success", "all")
	run(schedule, "east", "one", "success", "one")
	run(schedule, "east", "", "success", "one")
	v = list(false, 1)
	if v[0].Owner != u.Username || v[0].State != "acknowledged" {
		t.Fatal(v)
	}
	recovery := run(schedule, "east", "", "success", "all")
	list(false, 0)
	if h := list(true, 1)[0]; h.State != "recovered" || h.Recovery != recovery {
		t.Fatal(h)
	}
	run(schedule, "east", "", "failed", "")
	run(schedule, "east", "", "success", "all")
	i = list(false, 1)[0]
	if i.Verified || i.Count != 1 || s.ChangeIncident(ctx, i.ID, p.ID, "admin", "", "", true, i.Revision) == nil {
		t.Fatal(i)
	}
	check(s.ChangeIncident(ctx, i.ID, p.ID, "admin", "", "confirmed manually", true, i.Revision))
	list(true, 2)
	var audits int
	check(s.pool.QueryRow(ctx, `SELECT count(*) FROM activity WHERE project_id=$1 AND action LIKE 'incident.%' AND detail=''`, p.ID).Scan(&audits))
	if audits != 3 {
		t.Fatal(audits)
	}
	check(s.migrate(ctx))
	orphan := &model.Run{ProjectID: p.ID, Status: model.StatusRunning}
	check(s.CreateRun(ctx, orphan))
	check(s.MarkOrphansFailed(ctx))
	if v := list(false, 1); v[0].Verified || v[0].Latest != orphan.ID {
		t.Fatal(v)
	}
	check(s.FilterActivity(denied, ActivityFilter{Category: "incident"}, 0, func(*model.Activity) error { t.Fatal("hidden incident in audit"); return nil }))
	_, e = s.pool.Exec(ctx, "DELETE FROM runs WHERE project_id=$1", p.ID)
	check(e)
	list(true, 0)
}
