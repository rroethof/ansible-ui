package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
	"time"
)

func TestDailyScopeAndRetention(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := &model.Project{Name: "Daily", Slug: "daily"}
	check(s.CreateProject(ctx, p))
	u := &model.User{Username: "viewer"}
	check(s.CreateUser(ctx, u, "unused"))
	tpl := &model.Template{Name: "task", ProjectID: p.ID, Playbook: "a.yml"}
	check(s.CreateTemplate(ctx, tpl))
	allowed := WithAccess(ctx, Access{p.ID: Grant{Caps: []string{model.CapView}}})
	denied := WithAccess(ctx, Access{})
	check(s.PinTask(allowed, u.ID, tpl.ID, true))
	for _, inv := range []string{"east", "west"} {
		r := &model.Run{TemplateID: &tpl.ID, ProjectID: p.ID, InventoryName: "same", Source: &model.LaunchSource{InventoryID: inv}, TriggeredBy: u.Username}
		check(s.CreateRun(ctx, r))
		check(s.FinishRun(ctx, r.ID, "failed", 2, model.RunStats{}, []byte("node1"), nil))
	}
	got, err := s.Shortcuts(allowed, u)
	check(err)
	if len(got) != 1 || !got[0].Pinned || got[0].Recent == nil {
		t.Fatal(got)
	}
	hidden, err := s.Shortcuts(denied, u)
	check(err)
	if len(hidden) != 0 {
		t.Fatal("revoked shortcut")
	}
	observe := func(c context.Context, n int, pruned bool) {
		seen := map[string]bool{}
		gap, err := s.Observations(c, "", "node1", "", 0, func(o Observation) { seen[o.InventoryID] = true })
		check(err)
		if gap != pruned || len(seen) != n {
			t.Fatalf("gap=%v inventories=%v", gap, seen)
		}
	}
	observe(allowed, 2, false)
	var east []string
	_, err = s.Observations(allowed, p.ID, "node1", "east", 0, func(o Observation) { east = append(east, o.InventoryID) })
	check(err)
	if len(east) != 1 || east[0] != "east" {
		t.Fatal(east)
	}
	for _, name := range []string{"east", "west"} {
		inv := &model.Inventory{ProjectID: p.ID, Name: name, Content: "node1"}
		check(s.CreateInventory(ctx, inv))
		for n, host := range []string{"node1", "node1", "another"} {
			_, e := s.RecordResolution(ctx, inv, time.Now().UTC().Add(time.Duration(n)*time.Minute), "complete", 1, []Membership{{Name: []string{"web", "db", "db"}[n], Hosts: []string{host}}})
			check(e)
		}
		events, e := s.HostMemberships(allowed, p.ID, inv.ID, "node1")
		check(e)
		if len(events) != 3 || !events[0].Baseline || events[1].Before[0] != "web" || events[1].Groups[0] != "db" || len(events[2].Groups) != 0 {
			t.Fatal(events)
		}
	}
	hiddenEvents, e := s.HostMemberships(denied, p.ID, "", "node1")
	check(e)
	if len(hiddenEvents) > 0 {
		t.Fatal("membership visible after revocation")
	}
	observe(denied, 0, false)
	_, err = s.pool.Exec(ctx, "UPDATE runs SET created_at=now()-interval '10 days'")
	check(err)
	_, err = s.DeleteRunsOlderThan(ctx, 7)
	check(err)
	observe(allowed, 0, true)
	observe(denied, 0, false)
}
