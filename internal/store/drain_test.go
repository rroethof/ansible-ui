package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
)

func TestDrainingAtClaimAndAfterRegistration(t *testing.T) {
	ctx := context.Background()
	s := isolatedStore(t)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	p := &model.Project{Name: "Lab", Slug: "lab"}
	check(s.CreateProject(ctx, p))
	check(s.SetSetting(ctx, "maintenance", "false"))
	job := &model.Run{ProjectID: p.ID, Status: model.StatusQueued}
	check(s.CreateRun(ctx, job))
	agent := &model.Runner{URL: "ws://lab", Tags: []string{"default", "site"}}
	check(s.UpsertRunner(ctx, agent))
	check(s.DrainRunner(ctx, agent.ID, true))
	check(s.UpsertRunner(ctx, agent))
	check(s.HeartbeatRunner(ctx, agent.ID, model.RunnerHealth{Hits: 4}))
	check(s.migrate(ctx))
	for _, tag := range agent.Tags {
		pool, e := s.ListOnlineRunnersByTag(ctx, tag)
		check(e)
		if len(pool) != 0 {
			t.Fatal("drain lost", tag)
		}
	}
	ok, e := s.ClaimQueuedRun(ctx, job.ID, agent.ID)
	check(e)
	if ok {
		t.Fatal("stale dispatch passed drain")
	}
	check(s.DrainRunner(ctx, agent.ID, false))
	ok, e = s.ClaimQueuedRun(ctx, job.ID, agent.ID)
	check(e)
	if !ok {
		t.Fatal("resume failed")
	}
	check(s.DrainRunner(ctx, agent.ID, true))
	load, e := s.CountActiveRunsByRunner(ctx)
	check(e)
	if load[agent.ID] != 1 {
		t.Fatal("drain interrupted work")
	}
}
