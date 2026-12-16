package store

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rroethof/ansible-ui/internal/model"
)

// Run against a disposable PostgreSQL instance. Isolate all tables in a
// per-test schema and use separate connections for competing transactions.
func isolatedStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("AUI_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set AUI_TEST_DATABASE_URL to run account integration tests")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	schema := NewID("account_test")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") })
	s := &Store{pool: pool}
	if err = s.migrate(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}
func TestAccountLifecycle(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	var err error
	one := &model.User{Username: "one", Role: "admin"}
	two := &model.User{Username: "two", Role: "admin"}
	for _, u := range []*model.User{one, two} {
		if err = s.CreateUser(ctx, u, "$2-test"); err != nil {
			t.Fatal(err)
		}
	}
	ext, err := s.UpsertExternalUser(ctx, "directory", "user@example.org", "user")
	if err != nil {
		t.Fatal(err)
	}
	rev := int64(0)
	role := "admin"
	if !errors.Is(s.EditAccount(ctx, one.ID, ext.ID, AccountEdit{Revision: &rev, Role: &role}), ErrAccountConflict) {
		t.Fatal("directory role editable")
	}
	block := true
	edit := AccountEdit{Revision: &rev, Suspended: &block}
	if err = s.EditAccount(ctx, one.ID, ext.ID, edit); err != nil {
		t.Fatal(err)
	}
	if _, err = s.UpsertExternalUser(ctx, "directory", "user@example.org", "admin"); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(s.SetUserRole(ctx, ext.ID, "admin"), ErrAccountConflict) {
		t.Fatal("suspended directory account remapped")
	}
	if _, _, err = s.FactorState(ctx, ext.ID, ""); err == nil {
		t.Fatal("suspended account accepted")
	}
	results := make(chan error, 2)
	go func() { results <- s.EditAccount(ctx, one.ID, two.ID, edit) }()
	go func() { results <- s.EditAccount(ctx, two.ID, one.ID, edit) }()
	success := 0
	for range 2 {
		if err := <-results; err == nil {
			success++
		} else if !errors.Is(err, ErrAccountConflict) {
			t.Fatal(err)
		}
	}
	if success != 1 {
		t.Fatalf("expected one successful update, got %d", success)
	}
	var active string
	if err = s.pool.QueryRow(ctx, "SELECT id FROM users WHERE role='admin' AND NOT suspended").Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(s.SetUserRole(ctx, active, "user"), ErrAccountConflict) {
		t.Fatal("removed final active admin")
	}
}
