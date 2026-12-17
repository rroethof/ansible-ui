package store

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func (s *Store) SecurityFindings(ctx context.Context) ([]byte, error) {
	var data []byte
	err := s.pool.QueryRow(ctx, `SELECT json_build_object(
 'active',(SELECT count(*) FROM users WHERE NOT suspended),
 'unknown',(SELECT count(*) FROM users WHERE NOT suspended AND last_login IS NULL),
 'missing',(SELECT json_agg(json_build_object('name',username,'id',id) ORDER BY username) FROM users WHERE NOT suspended AND NOT two_factor_enabled AND NOT email_otp_enabled),
 'stale',(SELECT json_agg(json_build_object('name',username,'id',id,'date',last_login) ORDER BY last_login) FROM users WHERE NOT suspended AND last_login<now()-interval '90 days'),
 'open',(SELECT json_agg(json_build_object('name',p.name,'id',p.id) ORDER BY p.name) FROM projects p WHERE p.visibility='open'),
 'tokens',(SELECT json_agg(json_build_object('name',coalesce(a.name,u.username) || ' · ' || t.name,'id',u.id,'date',t.expires_at) ORDER BY t.expires_at) FROM api_tokens t JOIN users u ON u.id=t.user_id LEFT JOIN service_accounts a ON a.id=t.service_id WHERE t.expires_at BETWEEN now() AND now()+interval '30 days'))`).Scan(&data)
	return data, err
}

// Reserve an attempt before verification so concurrent requests and replicas share a limit.
func (s *Store) AllowAttempt(ctx context.Context, key string, limit int) (bool, error) {
	ct, err := s.pool.Exec(ctx, `INSERT INTO login_limits VALUES($1,1,now()+interval '10 minutes')
 ON CONFLICT(key_hash) DO UPDATE SET
 attempts=CASE WHEN login_limits.expires_at<=now() THEN 1 ELSE login_limits.attempts+1 END,
 expires_at=CASE WHEN login_limits.expires_at<=now() THEN excluded.expires_at ELSE login_limits.expires_at END
 WHERE login_limits.expires_at<=now() OR login_limits.attempts<$2`, key, limit)
	return ct.RowsAffected() == 1, err
}
func (s *Store) ClearAttempts(ctx context.Context, key string) {
	_, _ = s.pool.Exec(ctx, "DELETE FROM login_limits WHERE key_hash=$1", key)
}

func (s *Store) FreshSession(ctx context.Context, token string) bool {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sessions WHERE token=$1 AND confirmed_at>now()-interval '5 minutes')`, token).Scan(&ok)
	return err == nil && ok
}
func (s *Store) ConfirmSession(ctx context.Context, id, token string, step int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if step >= 0 {
			ct, err := tx.Exec(ctx, `UPDATE users SET last_totp_step=$2 WHERE id=$1 AND last_totp_step<$2 AND two_factor_enabled`, id, step)
			if err != nil {
				return err
			}
			if ct.RowsAffected() != 1 {
				return ErrNotFound
			}
		}
		ct, err := tx.Exec(ctx, `UPDATE sessions SET confirmed_at=now() FROM users u WHERE sessions.token=$1 AND sessions.user_id=$2 AND u.id=sessions.user_id AND sessions.factor_version=u.factor_version AND NOT u.suspended`, token, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Store) RemainingCodes(ctx context.Context, id string) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM recovery_codes c JOIN users u ON c.user_id=u.id AND c.version=u.factor_version WHERE u.id=$1`, id).Scan(&n)
	return n, err
}
func (s *Store) ReplaceCodes(ctx context.Context, id, session string, digests []string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var version int64
		if err := tx.QueryRow(ctx, `SELECT u.factor_version FROM users u JOIN sessions s ON s.user_id=u.id AND s.factor_version=u.factor_version WHERE u.id=$1 AND u.two_factor_enabled AND s.token=$2 FOR UPDATE OF u`, id, session).Scan(&version); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM recovery_codes WHERE user_id=$1", id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM login_challenges WHERE user_id=$1 AND kind='recovery'", id); err != nil {
			return err
		}
		for _, d := range digests {
			if _, err := tx.Exec(ctx, "INSERT INTO recovery_codes(user_id,version,digest) VALUES($1,$2,$3)", id, version, d); err != nil {
				return err
			}
		}
		return nil
	})
}

// Consume the code and rotate the challenge. No session is granted until a
// new authenticator proves possession. Cancelling leaves the old factor intact.
func (s *Store) Recover(ctx context.Context, c Challenge, hash, next, digest string, secret []byte) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var version int64
		if err := tx.QueryRow(ctx, "SELECT factor_version FROM users WHERE id=$1 AND two_factor_enabled AND NOT suspended FOR UPDATE", c.UserID).Scan(&version); err != nil {
			return err
		}
		if version != c.Version {
			return ErrNotFound
		}
		ct, err := tx.Exec(ctx, "DELETE FROM recovery_codes WHERE user_id=$1 AND version=$2 AND digest=$3", c.UserID, c.Version, digest)
		if err != nil {
			return err
		}
		if ct.RowsAffected() != 1 {
			return ErrNotFound
		}
		ct, err = tx.Exec(ctx, `UPDATE login_challenges SET token_hash=$1,kind='recovery',secret=$2,attempts=0 WHERE token_hash=$3 AND user_id=$4 AND version=$5 AND kind='totp' AND expires_at>now()`, next, secret, hash, c.UserID, c.Version)
		if err != nil {
			return err
		}
		if ct.RowsAffected() != 1 {
			return ErrNotFound
		}
		return nil
	})
}
