package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
)

func TestMaintenanceQueueAndPreview(t *testing.T) {
	ctx := context.Background()
	s := isolatedStore(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := &model.Project{Name: "Demo", Slug: "demo"}
	check(s.CreateProject(ctx, p))
	check(s.UpsertRunner(ctx, &model.Runner{ID: "test", URL: "ws://test"}))
	r := &model.Run{ProjectID: p.ID, Status: model.StatusQueued, InventoryName: "lab", Commit: "abc", Source: &model.LaunchSource{InventoryID: "inv_lab", TemplateID: "tpl_old"}}
	check(s.CreateRun(ctx, r))
	done := &model.Run{ProjectID: p.ID, Status: model.StatusFailed}
	check(s.CreateRun(ctx, done))
	_, err := s.pool.Exec(ctx, `UPDATE runs SET created_at=now()-interval '10 days'`)
	check(err)
	check(s.SetSetting(ctx, "maintenance", "true"))
	check(s.migrate(ctx))
	claimed, err := s.ClaimQueuedRun(ctx, r.ID, "test")
	check(err)
	if claimed {
		t.Fatal("paused run dispatched")
	}
	m, err := s.Preview(ctx, 2, 0)
	check(err)
	if !m.Paused || m.Queued != 1 || m.Runs != 1 || m.Events != 0 || m.Database == 0 {
		t.Fatal(m)
	}
	m, err = s.Preview(ctx, 0, 0)
	check(err)
	if m.Runs != 0 {
		t.Fatal(m)
	}
	check(s.SetSetting(ctx, "maintenance", "false"))
	claimed, err = s.ClaimQueuedRun(ctx, r.ID, "test")
	check(err)
	if !claimed {
		t.Fatal("resume failed")
	}
	stored, err := s.GetRun(ctx, r.ID)
	check(err)
	if stored.InventoryName != "lab" || stored.Commit != "abc" || stored.Source == nil || *stored.Source != *r.Source {
		t.Fatal("launch context lost")
	}
	finished, err := s.FinishedRunIDs(ctx, []string{r.ID, done.ID, "missing"})
	check(err)
	if len(finished) != 1 || finished[0] != done.ID {
		t.Fatal(finished)
	}
	ids, err := s.DeleteRunsOlderThan(ctx, 2)
	check(err)
	if len(ids) != 1 || ids[0] != done.ID {
		t.Fatal(ids)
	}
}
