package store

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/rroethof/ansible-ui/internal/model"
)

type Grant struct {
	Role   string   `json:"role"`
	Source string   `json:"source"`
	Caps   []string `json:"caps"`
}

func ResolveGrant(admin bool, visibility, local, mapped string, custom []string) Grant {
	g := Grant{Source: visibility}
	switch {
	case admin:
		g.Role = "admin"
		g.Source = "global"
	case local != "":
		g.Role = local
		g.Source = "local"
	case mapped != "":
		g.Role = mapped
		g.Source = "ldap"
	case visibility == "internal":
		g.Role = "viewer"
	case visibility == "open":
		g.Role = "admin"
	}
	g.Caps = model.BuiltinRoleCaps(g.Role)
	if g.Role != "" && g.Caps == nil {
		g.Caps = custom
	}
	return g
}

type accessKey struct{}
type Access map[string]Grant

func (s *Store) Grants(ctx context.Context, userID string) (Access, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id,p.visibility,coalesce(m.role,''),coalesce(g.role,''),coalesce(c.permissions,'[]')
 FROM projects p LEFT JOIN project_members m ON m.project_id=p.id AND m.user_id=$1
 LEFT JOIN ldap_project_grants g ON g.project_id=p.id AND g.user_id=$1
 LEFT JOIN custom_roles c ON c.id=m.role`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	a := Access{}
	for rows.Next() {
		var id, v, l, d string
		var caps []string
		if err = rows.Scan(&id, &v, &l, &d, &caps); err != nil {
			return nil, err
		}
		a[id] = ResolveGrant(false, v, l, d, caps)
	}
	return a, rows.Err()
}
func WithAccess(ctx context.Context, a Access) context.Context {
	return context.WithValue(ctx, accessKey{}, a)
}
func AccessFor(ctx context.Context) Access { a, _ := ctx.Value(accessKey{}).(Access); return a }
func VisibleIDs(ctx context.Context) []string {
	a := AccessFor(ctx)
	if a == nil {
		return nil
	}
	out := []string{}
	for id, g := range a {
		if slices.Contains(g.Caps, model.CapView) {
			out = append(out, id)
		}
	}
	return out
}
func (s *Store) SetVisibility(ctx context.Context, pid, v string) error {
	_, err := s.pool.Exec(ctx, "UPDATE projects SET visibility=$2,review_access=false WHERE id=$1", pid, v)
	return err
}

type DirectoryRule struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}
type DirectoryUser struct {
	ID       string   `json:"id"`
	Username string   `json:"username"`
	Admin    bool     `json:"admin"`
	Local    string   `json:"local"`
	Mapped   string   `json:"mapped"`
	Custom   []string `json:"custom"`
}

func (s *Store) DirectoryState(ctx context.Context, pid string) (rules []DirectoryRule, users []DirectoryUser, err error) {
	if err = s.pool.QueryRow(ctx, "SELECT ldap_rules FROM projects WHERE id=$1", pid).Scan(&rules); err != nil {
		return
	}
	rows, e := s.pool.Query(ctx, `SELECT u.id,u.username,u.role='admin',coalesce(m.role,''),coalesce(g.role,''),coalesce(c.permissions,'[]')
 FROM users u LEFT JOIN project_members m ON m.project_id=$1 AND m.user_id=u.id
 LEFT JOIN custom_roles c ON c.id=m.role
 LEFT JOIN ldap_project_grants g ON g.project_id=$1 AND g.user_id=u.id
 WHERE (u.last_provider='ldap' AND u.password_hash='!external-auth-no-local-login') OR g.user_id IS NOT NULL ORDER BY u.id`, pid)
	if e != nil {
		err = e
		return
	}
	users, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DirectoryUser])
	return
}
func MatchGroups(rules []DirectoryRule, groups []string) (string, []string) {
	var role string
	matches := []string{}
	for _, rule := range rules {
		for _, group := range groups {
			if strings.EqualFold(strings.TrimSpace(group), rule.Group) {
				if role == "" {
					role = rule.Role
				}
				matches = append(matches, rule.Group)
				break
			}
		}
	}
	return role, matches
}

var ErrStaleAccess = errors.New("access preview expired")

func (s *Store) ReplaceDirectory(ctx context.Context, pid string, prev, rules []DirectoryRule, grants map[string]string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "UPDATE projects SET ldap_rules=$2 WHERE id=$1 AND ldap_rules=$3", pid, rules, prev)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrStaleAccess
	}
	if _, err = tx.Exec(ctx, "DELETE FROM ldap_project_grants WHERE project_id=$1", pid); err != nil {
		return err
	}
	for uid, role := range grants {
		if role != "" {
			if _, err = tx.Exec(ctx, "INSERT INTO ldap_project_grants(project_id,user_id,role) VALUES($1,$2,$3)", pid, uid, role); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

// Re-evaluate only this directory identity. Local roles are never changed.
func (s *Store) RefreshDirectory(ctx context.Context, uid string, groups []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT id,ldap_rules FROM projects WHERE ldap_rules <> '[]' ORDER BY id FOR SHARE`)
	if err != nil {
		return err
	}
	type mapping struct {
		ID    string
		Rules []DirectoryRule
	}
	mappings, err := pgx.CollectRows(rows, pgx.RowToStructByPos[mapping])
	if err != nil {
		return err
	}
	for _, m := range mappings {
		role, _ := MatchGroups(m.Rules, groups)
		if role == "" {
			_, err = tx.Exec(ctx, "DELETE FROM ldap_project_grants WHERE project_id=$1 AND user_id=$2", m.ID, uid)
		} else {
			_, err = tx.Exec(ctx, `INSERT INTO ldap_project_grants(project_id,user_id,role) SELECT $1,id,$3 FROM users WHERE id=$2 AND password_hash='!external-auth-no-local-login' ON CONFLICT(project_id,user_id) DO UPDATE SET role=excluded.role`, m.ID, uid, role)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
