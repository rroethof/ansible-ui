package store

import "context"

// Count attempts across sessions, including restarts and cancellations.
func (s *Store) FactorChangeAttempt(ctx context.Context, id string) (bool, error) {
	ct, err := s.pool.Exec(ctx, `INSERT INTO factor_changes(user_id,attempts,expires_at)
 VALUES($1,1,now()+interval '10 minutes')
 ON CONFLICT(user_id) DO UPDATE SET
 attempts=CASE WHEN factor_changes.expires_at<=now() THEN 1 ELSE factor_changes.attempts+1 END,
 expires_at=CASE WHEN factor_changes.expires_at<=now() THEN excluded.expires_at ELSE factor_changes.expires_at END,
 pending=CASE WHEN factor_changes.expires_at>now() THEN factor_changes.pending END
 WHERE factor_changes.attempts<10 OR factor_changes.expires_at<=now()`, id)
	return ct.RowsAffected() == 1, err
}

func (s *Store) BeginFactorChange(ctx context.Context, id, session string, old, next []byte, step int64) (bool, error) {
	ct, err := s.pool.Exec(ctx, `WITH verified AS (
 UPDATE users SET last_totp_step=$5 WHERE id=$1 AND two_factor_enabled AND totp_secret=$3 AND last_totp_step<$5
 RETURNING factor_version)
 UPDATE factor_changes SET pending=$4,session_hash=$2,version=verified.factor_version,expires_at=now()+interval '10 minutes'
 FROM verified WHERE user_id=$1`, id, session, old, next, step)
	return ct.RowsAffected() == 1, err
}

func (s *Store) PendingFactor(ctx context.Context, id, session string) (secret []byte, err error) {
	err = s.pool.QueryRow(ctx, `SELECT pending FROM factor_changes WHERE user_id=$1 AND session_hash=$2 AND expires_at>now() AND pending IS NOT NULL`, id, session).Scan(&secret)
	return
}

func (s *Store) CancelFactorChange(ctx context.Context, id, session string) error {
	_, err := s.pool.Exec(ctx, `UPDATE factor_changes SET pending=NULL WHERE user_id=$1 AND session_hash=$2`, id, session)
	return err
}

// Consume the verified pending secret once. Versioning invalidates old sessions,
// browser trust and outstanding login challenges in the same statement.
func (s *Store) FinishFactorChange(ctx context.Context, id, session string, next []byte, step int64) (bool, error) {
	ct, err := s.pool.Exec(ctx, `WITH confirmed AS (
 DELETE FROM factor_changes WHERE user_id=$1 AND session_hash=$2 AND pending=$3 AND expires_at>now()
 RETURNING version)
 UPDATE users SET totp_secret=$3,last_totp_step=$4,factor_version=factor_version+1
 FROM confirmed WHERE id=$1 AND two_factor_enabled AND factor_version=confirmed.version`, id, session, next, step)
	return ct.RowsAffected() == 1, err
}
