package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
	"slices"
	"testing"
)

func TestProjectMigrationAndGrants(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user, err := s.UpsertExternalUser(ctx, "directory", "", model.RoleUser)
	check(err)
	other := &model.User{Username: "local"}
	check(s.CreateUser(ctx, other, "!"))
	_, err = s.pool.Exec(ctx, `ALTER TABLE projects DROP COLUMN visibility, DROP COLUMN review_access;
 INSERT INTO projects(id,name,slug,path) VALUES ('old','old','old','old'),('team','team','team','team')`)
	check(err)
	check(s.SetProjectMember(ctx, "team", user.ID, "editor"))
	check(s.migrate(ctx))
	expect := func(uid, pid, role string) {
		t.Helper()
		grants, err := s.Grants(ctx, uid)
		check(err)
		if grants[pid].Role != role {
			t.Fatalf("%s got %v want %s", pid, grants[pid], role)
		}
	}
	expect(user.ID, "old", "admin")
	expect(user.ID, "team", "editor")
	expect(other.ID, "team", "viewer")
	team, err := s.GetProject(ctx, "team")
	check(err)
	if !team.Review || team.Visibility != "internal" {
		t.Fatal(team)
	}
	check(s.RemoveProjectMember(ctx, "team", user.ID))
	check(s.migrate(ctx))
	expect(user.ID, "team", "viewer")
	p := &model.Project{Name: "new", Slug: "new", Creator: other.ID}
	check(s.CreateProject(ctx, p))
	expect(user.ID, p.ID, "")
	expect(other.ID, p.ID, "admin")
	check(s.RemoveProjectMember(ctx, p.ID, other.ID))
	expect(other.ID, p.ID, "")
	check(s.SetVisibility(ctx, "old", "private"))
	check(s.migrate(ctx))
	old, err := s.GetProject(ctx, "old")
	check(err)
	if old.Review || old.Visibility != "private" {
		t.Fatal(old)
	}
	rules := []DirectoryRule{{Group: "CN=Ops", Role: "editor"}, {Group: "CN=admins", Role: "admin"}}
	check(s.ReplaceDirectory(ctx, p.ID, []DirectoryRule{}, rules, map[string]string{user.ID: "editor"}))
	expect(user.ID, p.ID, "editor")
	custom := &model.CustomRole{Name: "operator", Permissions: []string{"view", "run"}}
	check(s.CreateCustomRole(ctx, custom))
	check(s.SetProjectMember(ctx, p.ID, user.ID, custom.ID))
	check(s.RefreshDirectory(ctx, user.ID, []string{"cn=ops", "cn=admins"}))
	grants, err := s.Grants(ctx, user.ID)
	check(err)
	if grants[p.ID].Source != "local" || !slices.Equal(grants[p.ID].Caps, custom.Permissions) {
		t.Fatal(grants)
	}
	check(s.RemoveProjectMember(ctx, p.ID, user.ID))
	expect(user.ID, p.ID, "editor")
	check(s.RefreshDirectory(ctx, user.ID, []string{"CN=Ops-Other"}))
	expect(user.ID, p.ID, "")
	if ResolveGrant(true, "private", "viewer", "", nil).Role != "admin" {
		t.Fatal("global administrator")
	}
}
