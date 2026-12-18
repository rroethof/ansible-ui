package store

import (
	"context"
	"testing"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestApprovalRecheckAndExpiry(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p := &model.Project{Name: "lab", Slug: "lab"}
	check(s.CreateProject(ctx, p))
	u := &model.User{Username: "manager", Role: model.RoleAdmin}
	check(s.CreateUser(ctx, u, ""))
	if !s.CanLaunchAs(ctx, u.ID, p.ID, model.CapManage) {
		t.Fatal("missing initial grant")
	}
	_, err := s.pool.Exec(ctx, "UPDATE users SET suspended=true WHERE id=$1", u.ID)
	check(err)
	if s.CanLaunchAs(ctx, u.ID, p.ID, model.CapManage) {
		t.Fatal("suspended user retained access")
	}
	r := &model.Run{ProjectID: p.ID, Status: model.StatusAwaiting, Source: &model.LaunchSource{Approval: &model.Approval{Expires: time.Now().Add(-time.Minute)}}}
	check(s.CreateRunWithEnvelope(ctx, r, []byte("test")))
	expired, err := s.ExpiredApprovals(ctx)
	check(err)
	if len(expired) != 1 || expired[0].ID != r.ID || s.Decide(ctx, r, true, "late") {
		t.Fatal("expired approval")
	}
	if !s.Decide(ctx, r, false, "expired") || s.Decide(ctx, r, false, "duplicate") {
		t.Fatal("decision was not atomic")
	}
	var dropped bool
	check(s.pool.QueryRow(ctx, "SELECT launch_envelope IS NULL FROM runs WHERE id=$1", r.ID).Scan(&dropped))
	if !dropped {
		t.Fatal("envelope retained")
	}
}
