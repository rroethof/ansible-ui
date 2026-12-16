package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type Device struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Device    string     `json:"device"`
	Peer      string     `json:"peer"`
	Created   time.Time  `json:"created"`
	Expires   time.Time  `json:"expires"`
	LastLogin *time.Time `json:"lastLogin,omitempty"`
	Current   bool       `json:"current"`
}

func (s *Store) Devices(ctx context.Context, user, session, trust string) ([]Device, error) {
	rows, err := s.pool.Query(ctx, `SELECT b.public_id::text,'browser',b.device,b.peer,COALESCE(b.trusted_at,b.expires_at-interval '720 hours'),b.expires_at,b.last_login,b.token_hash=$3
 FROM trusted_browsers b JOIN users u ON u.id=b.user_id
 WHERE b.user_id=$1 AND b.version=u.factor_version AND b.expires_at>now()
 UNION ALL
 SELECT s.public_id::text,'session',s.device,s.peer,s.created_at,s.expires_at,NULL,s.token=$2
 FROM sessions s JOIN users u ON u.id=s.user_id
 WHERE s.user_id=$1 AND s.factor_version=u.factor_version AND s.expires_at>now()
 AND (s.verified OR (NOT u.two_factor_enabled AND NOT u.email_otp_enabled AND
 EXISTS(SELECT 1 FROM app_settings WHERE key='auth.require2fa' AND value='false')))
 ORDER BY 2,5 DESC`, user, session, trust)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Device])
}

func (s *Store) RevokeSession(ctx context.Context, user, id string) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1 AND public_id::text=$2`, user, id)
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// Lock the same rows as CompleteLogin before removing associated sessions.
// Expiration alone detaches sessions without shortening their normal lifetime.
func (s *Store) RevokeBrowsers(ctx context.Context, user, id string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT public_id::text FROM trusted_browsers WHERE user_id=$1 AND ($2='' OR public_id::text=$2) ORDER BY public_id FOR UPDATE`, user, id)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		if len(ids) == 0 && id != "" {
			return ErrNotFound
		}
		if _, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id=$1 AND browser_id::text=ANY($2::text[])`, user, ids); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM trusted_browsers WHERE user_id=$1 AND public_id::text=ANY($2::text[])`, user, ids)
		return err
	})
}
