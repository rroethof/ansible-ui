package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rroethof/ansible-ui/internal/model"
)

func (s *Store) CreateService(ctx context.Context, a *model.ServiceAccount) error {
	a.ID = NewID("svc")
	tag, err := s.pool.Exec(ctx, `INSERT INTO service_accounts(id,name,purpose,owner_id,project_id,allow_run)
 SELECT $1,$2,$3,id,$5,$6 FROM users WHERE id=$4 AND NOT suspended AND NOT must_change`, a.ID, a.Name, a.Purpose, a.OwnerID, a.ProjectID, a.AllowRun)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return err
}

const serviceSelect = `SELECT a.id,a.name,a.purpose,a.owner_id,u.username,a.project_id,a.allow_run FROM service_accounts a JOIN users u ON a.owner_id=u.id`

func (s *Store) Services(ctx context.Context) ([]model.ServiceAccount, error) {
	rows, err := s.pool.Query(ctx, serviceSelect+" ORDER BY a.name")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[model.ServiceAccount])
}
func (s *Store) Service(ctx context.Context, id string) (a model.ServiceAccount, err error) {
	err = s.pool.QueryRow(ctx, serviceSelect+" WHERE a.id=$1", id).Scan(&a.ID, &a.Name, &a.Purpose, &a.OwnerID, &a.Owner, &a.ProjectID, &a.AllowRun)
	return
}
func (s *Store) DeleteService(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, "DELETE FROM service_accounts WHERE id=$1", id)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return err
}

// Only migrated personal tokens may lack a project or expiry.
func (s *Store) CreateToken(ctx context.Context, t *model.APIToken, digest string) error {
	if t.ProjectID == "" || t.ExpiresAt == nil {
		return errors.New("missing token scope")
	}
	t.ID = NewID("tok")
	return s.pool.QueryRow(ctx, `INSERT INTO api_tokens(id,user_id,name,token_hash,prefix,expires_at,project_id,allow_run,service_id)
 SELECT $1,id,$3,$4,$5,$6,$7,$8,NULLIF($9,'') FROM users WHERE id=$2 AND NOT suspended AND NOT must_change RETURNING created_at`,
		t.ID, t.UserID, t.Name, digest, t.Prefix, t.ExpiresAt, t.ProjectID, t.AllowRun, t.ServiceID).Scan(&t.CreatedAt)
}

func (s *Store) TokenUser(ctx context.Context, digest string) (*model.User, *model.APIToken, error) {
	var u model.User
	var t model.APIToken
	err := s.pool.QueryRow(ctx, `SELECT u.id,u.username,u.email,u.role,u.created_at,t.id,coalesce(t.project_id,''),coalesce(t.service_id,''),t.allow_run AND (t.service_id IS NULL OR a.allow_run)
 FROM api_tokens t JOIN users u ON u.id=t.user_id
 LEFT JOIN service_accounts a ON a.id=t.service_id
 WHERE NOT u.suspended AND NOT u.must_change AND t.token_hash=$1
 AND (t.expires_at IS NULL OR t.expires_at>now())
 AND (t.service_id IS NULL OR (a.owner_id=u.id AND a.project_id=t.project_id))`, digest).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt, &t.ID, &t.ProjectID, &t.ServiceID, &t.AllowRun)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, ErrNotFound
	}
	t.UserID = u.ID
	return &u, &t, err
}

func (s *Store) TouchToken(ctx context.Context, id string) {
	_, _ = s.pool.Exec(ctx, "UPDATE api_tokens SET last_used_at=now() WHERE id=$1", id)
}

const tokenFields = `id,user_id,name,prefix,last_used_at,expires_at,created_at,coalesce(project_id,''),coalesce(service_id,''),allow_run,rotated_at`

func scanToken(row rowScanner) (*model.APIToken, error) {
	var t model.APIToken
	err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.LastUsedAt, &t.ExpiresAt, &t.CreatedAt, &t.ProjectID, &t.ServiceID, &t.AllowRun, &t.RotatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &t, err
}

func (s *Store) ListTokens(ctx context.Context, uid, sid string) ([]*model.APIToken, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+tokenFields+` FROM api_tokens WHERE user_id=$1 AND service_id IS NOT DISTINCT FROM NULLIF($2,'') ORDER BY created_at`, uid, sid)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (*model.APIToken, error) { return scanToken(row) })
}
func (s *Store) RotateToken(ctx context.Context, uid, sid, id, digest, prefix string, expiry time.Time) (*model.APIToken, error) {
	return scanToken(s.pool.QueryRow(ctx, `UPDATE api_tokens SET token_hash=$4,prefix=$5,expires_at=$6,rotated_at=now(),last_used_at=NULL
 WHERE user_id=$1 AND service_id IS NOT DISTINCT FROM NULLIF($2,'') AND id=$3 AND project_id IS NOT NULL AND expires_at>now() RETURNING `+tokenFields, uid, sid, id, digest, prefix, expiry))
}
func (s *Store) DeleteToken(ctx context.Context, id, uid, sid string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM api_tokens WHERE id=$1 AND user_id=$2 AND service_id IS NOT DISTINCT FROM NULLIF($3,'')`, id, uid, sid)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return err
}
