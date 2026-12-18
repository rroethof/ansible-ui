package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestInventorySnapshots(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	p := &model.Project{Name: "lab", Slug: "lab"}
	check(s.CreateProject(ctx, p))
	inv := &model.Inventory{ProjectID: p.ID, Name: "test", Content: "alpha"}
	check(s.CreateInventory(ctx, inv))
	at := time.Now().UTC().Truncate(time.Second)
	record := func(n int, state, host string, total int) string {
		t.Helper()
		got, e := s.RecordResolution(ctx, inv, at.Add(time.Duration(n)*time.Second), state, total, []Membership{{Name: "lab", Hosts: []string{host}}})
		check(e)
		return got
	}
	history := func(n int, status string) SnapshotHistory {
		t.Helper()
		h, e := s.InventoryHistory(ctx, inv.ID)
		check(e)
		if h.Status != status || len(h.Versions) != n {
			t.Fatal(h)
		}
		return h
	}
	record(0, "complete", "alpha", 1)
	record(1, "complete", "alpha", 1)
	first := history(1, "complete").Versions[0].ID
	record(2, "complete", "beta", 1)
	record(3, "failed", "", 0)
	history(2, "failed")
	record(4, "complete", "", 0)
	history(2, "empty")
	record(5, "complete", "big", 10001)
	history(2, "incomplete")
	if record(4, "complete", "late", 1) != "stale" {
		t.Fatal("old result replaced newer status")
	}
	denied := WithAccess(ctx, Access{})
	if _, e := s.InventoryHistory(denied, inv.ID); e == nil {
		t.Fatal("history leaked")
	}
	if _, e := s.MembershipAt(denied, inv.ID, first); e == nil {
		t.Fatal("membership leaked")
	}
	if _, e := s.MembershipAt(ctx, "other", first); e == nil {
		t.Fatal("cross-inventory compare")
	}
	for n := 6; n < 30; n++ {
		record(n, "complete", fmt.Sprint(n), 1)
	}
	last := history(20, "complete").Versions[0].ID
	if _, e := s.MembershipAt(ctx, inv.ID, first); e == nil {
		t.Fatal("expired version returned")
	}
	r := &model.Run{ProjectID: p.ID, Playbook: "check.yml", Source: &model.LaunchSource{InventoryID: inv.ID}, Guard: &model.TargetGuard{Hosts: []string{"alpha", "beta"}}}
	check(s.CreateRun(ctx, r))
	previous := r.ID
	r.ID = ""
	r.Guard = &model.TargetGuard{Retry: true, Hosts: []string{"alpha"}}
	check(s.CreateRun(ctx, r))
	id, count, added, e := s.AddedTargets(ctx, r, inv.ID, []string{"beta", "gamma"})
	check(e)
	if id != previous || count != 2 || len(added) != 1 || added[0] != "gamma" {
		t.Fatal(id, count, added)
	}
	for _, c := range []context.Context{ctx, denied} {
		inventory := "another"
		if c == denied {
			inventory = inv.ID
		}
		id, _, _, e = s.AddedTargets(c, r, inventory, []string{"gamma"})
		check(e)
		if id != "" {
			t.Fatal("baseline leaked")
		}
	}
	check(s.DeleteInventory(ctx, inv.ID))
	if _, e := s.MembershipAt(ctx, inv.ID, last); e == nil {
		t.Fatal("snapshot survived deletion")
	}
}
