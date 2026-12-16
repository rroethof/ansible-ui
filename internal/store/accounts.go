package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrAccountConflict = errors.New("account protected or changed")

type AccountEdit struct {
	Revision  *int64  `json:"revision"`
	Email     *string `json:"email"`
	Role      *string `json:"role"`
	Suspended *bool   `json:"suspended"`
	Reset     bool    `json:"reset"`
}

// Serialize changes that could remove the last administrator, including
// directory role mappings. Recheck the actor after taking the lock.
func (s *Store) editAccount(ctx context.Context, actor, id string, in AccountEdit, remove bool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(82104105)"); err != nil {
			return err
		}
		mapping := actor == ""
		if !mapping {
			var admin bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND role='admin' AND NOT suspended AND NOT must_change)`, actor).Scan(&admin); err != nil {
				return err
			}
			if !admin || actor == id {
				return ErrAccountConflict
			}
		}
		var external, blocked, emailOTP bool
		var revision int64
		err := tx.QueryRow(ctx, `SELECT password_hash NOT LIKE '$2%',suspended,revision,email_otp_enabled FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&external, &blocked, &revision, &emailOTP)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if mapping && blocked {
			return ErrAccountConflict
		}
		if !mapping && !remove {
			if in.Revision == nil || *in.Revision != revision || (external && (in.Email != nil || in.Role != nil || in.Reset)) || (emailOTP && in.Email != nil) {
				return ErrAccountConflict
			}
		}
		if remove {
			_, err = tx.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
		} else {
			_, err = tx.Exec(ctx, `UPDATE users SET role=COALESCE($2,role),email=COALESCE($3,email),
 suspended=COALESCE($4,suspended),must_change=must_change OR $5,
 revision=revision+1,factor_version=factor_version+1 WHERE id=$1`, id, in.Role, in.Email, in.Suspended, in.Reset)
			if err == nil && (in.Reset || (in.Suspended != nil && *in.Suspended)) {
				_, err = tx.Exec(ctx, "DELETE FROM api_tokens WHERE user_id=$1", id)
			}
		}
		if err != nil {
			return err
		}
		var hasAdmin bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE role='admin' AND NOT suspended AND NOT must_change)`).Scan(&hasAdmin); err != nil {
			return err
		}
		if !hasAdmin {
			return ErrAccountConflict
		}
		return nil
	})
}

func (s *Store) EditAccount(ctx context.Context, actor, id string, in AccountEdit) error {
	if actor == "" {
		return ErrAccountConflict
	}
	return s.editAccount(ctx, actor, id, in, false)
}
func (s *Store) DeleteUser(ctx context.Context, actor, id string) error {
	if actor == "" {
		return ErrAccountConflict
	}
	return s.editAccount(ctx, actor, id, AccountEdit{}, true)
}
func (s *Store) SetUserRole(ctx context.Context, id, role string) error {
	return s.editAccount(ctx, "", id, AccountEdit{Role: &role}, false)
}

func (s *Store) ChangeRequiredPassword(ctx context.Context, id, old, next, session string) error {
	ct, err := s.pool.Exec(ctx, `UPDATE users u SET password_hash=$3,must_change=false,factor_version=factor_version+1,revision=revision+1
 WHERE id=$1 AND password_hash=$2 AND must_change AND NOT suspended AND EXISTS
 (SELECT 1 FROM sessions WHERE token=$4 AND user_id=u.id AND factor_version=u.factor_version AND expires_at>now())`, id, old, next, session)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrAccountConflict
	}
	return err
}

type AccountProject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type AccountEvent struct {
	Action string    `json:"action"`
	At     time.Time `json:"at"`
}

func (s *Store) AccountHistory(ctx context.Context, id string) ([]AccountProject, []AccountEvent, error) {
	rows, err := s.pool.Query(ctx, `SELECT p.id,p.name,CASE WHEN u.role='admin' THEN 'admin'
 WHEN m.role IS NOT NULL THEN COALESCE(c.name,m.role)
 WHEN g.role IS NOT NULL THEN g.role || ' (LDAP)'
 WHEN p.visibility='open' THEN 'admin (open)'
 WHEN p.visibility='internal' THEN 'viewer (internal)' ELSE 'no access' END FROM projects p CROSS JOIN users u
 LEFT JOIN ldap_project_grants g ON g.project_id=p.id AND g.user_id=u.id
 LEFT JOIN project_members m ON m.project_id=p.id AND m.user_id=u.id
 LEFT JOIN custom_roles c ON c.id=m.role WHERE u.id=$1 ORDER BY p.name`, id)
	if err != nil {
		return nil, nil, err
	}
	projects, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AccountProject])
	if err != nil {
		return nil, nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT a.action,a.created_at FROM activity a JOIN users u ON a.actor=u.username
 WHERE u.id=$1 AND a.created_at>=u.created_at ORDER BY a.created_at DESC LIMIT 10`, id)
	if err != nil {
		return nil, nil, err
	}
	events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[AccountEvent])
	return projects, events, err
}
