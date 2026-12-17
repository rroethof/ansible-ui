package store

import (
	"context"
	"testing"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestAutomationLifecycle(t *testing.T) {
	ctx := context.Background()
	s := isolatedStore(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	u := &model.User{Username: "owner"}
	check(s.CreateUser(ctx, u, "!"))
	p := &model.Project{Name: "one", Slug: "one", Creator: u.ID}
	check(s.CreateProject(ctx, p))
	_, err := s.pool.Exec(ctx, `INSERT INTO api_tokens(id,user_id,token_hash,prefix) VALUES('legacy',$1,'old-digest','old')`, u.ID)
	check(err)
	check(s.migrate(ctx))
	_, legacy, err := s.TokenUser(ctx, "old-digest")
	check(err)
	if legacy.ID != "legacy" || legacy.ProjectID != "" {
		t.Fatal("legacy scope changed")
	}
	personal, err := s.ListTokens(ctx, u.ID, "")
	check(err)
	if len(personal) != 1 || personal[0].ExpiresAt != nil {
		t.Fatal("legacy expiry changed")
	}
	a := &model.ServiceAccount{Name: "monitor", Purpose: "status", OwnerID: u.ID, ProjectID: p.ID}
	check(s.CreateService(ctx, a))
	if _, _, err = s.GetUserByUsername(ctx, a.Name); err == nil {
		t.Fatal("interactive identity exists")
	}
	expiry := time.Now().Add(time.Hour)
	tok := &model.APIToken{UserID: u.ID, Name: "test", ServiceID: a.ID, ProjectID: p.ID, ExpiresAt: &expiry}
	check(s.CreateToken(ctx, tok, "first"))
	s.TouchToken(ctx, tok.ID)
	service, err := s.ListTokens(ctx, u.ID, a.ID)
	check(err)
	if len(service) != 1 || service[0].LastUsedAt == nil || service[0].Token != "" {
		t.Fatal("unsafe or missing metadata")
	}
	if err = s.DeleteToken(ctx, tok.ID, u.ID, ""); err == nil {
		t.Fatal("personal API could revoke service token")
	}
	rotated, err := s.RotateToken(ctx, u.ID, a.ID, tok.ID, "second", "prefix", expiry)
	check(err)
	if rotated.RotatedAt == nil || rotated.LastUsedAt != nil {
		t.Fatal("rotation metadata")
	}
	denied := func(hash string) {
		t.Helper()
		if _, _, err := s.TokenUser(ctx, hash); err != ErrNotFound {
			t.Fatal("unexpected access", err)
		}
	}
	denied("first")
	_, got, err := s.TokenUser(ctx, "second")
	check(err)
	if got.ServiceID != a.ID || got.AllowRun {
		t.Fatal("scope changed")
	}
	_, err = s.pool.Exec(ctx, "UPDATE users SET suspended=true WHERE id=$1", u.ID)
	check(err)
	denied("second")
	_, err = s.pool.Exec(ctx, "UPDATE users SET suspended=false WHERE id=$1", u.ID)
	check(err)
	expired := time.Now().Add(-time.Hour)
	tok.ExpiresAt = &expired
	check(s.CreateToken(ctx, tok, "expired"))
	denied("expired")
	if _, err = s.RotateToken(ctx, u.ID, a.ID, tok.ID, "renew", "prefix", expiry); err == nil {
		t.Fatal("renewed expired token")
	}
	check(s.DeleteService(ctx, a.ID))
	denied("second")
	_, _, err = s.TokenUser(ctx, "old-digest")
	check(err)
}
