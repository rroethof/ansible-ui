package store

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

const Require2FA = "auth.require2fa"

type Challenge struct {
	UserID, Provider, Kind string
	Version                int64
	Secret                 []byte
}

func (s *Store) FactorState(ctx context.Context, id, trustHash string) (c Challenge, trusted bool, err error) {
	c.UserID = id
	err = s.pool.QueryRow(ctx, `
 SELECT factor_version,CASE WHEN two_factor_enabled THEN 'totp' WHEN email_otp_enabled THEN 'email' ELSE 'setup' END,
 EXISTS(SELECT 1 FROM trusted_browsers WHERE token_hash=$2 AND user_id=u.id AND version=u.factor_version AND expires_at>now())
 FROM users u WHERE id=$1 AND NOT suspended`, id, trustHash).Scan(&c.Version, &c.Kind, &trusted)
	return
}

func (s *Store) StartChallenge(ctx context.Context, hash string, c Challenge) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO login_challenges(token_hash,user_id,version,provider,kind,secret,expires_at)
 VALUES($1,$2,$3,$4,$5,$6,now()+interval '10 minutes')`, hash, c.UserID, c.Version, c.Provider, c.Kind, c.Secret)
	return err
}

func (s *Store) Challenge(ctx context.Context, hash string, attempt bool) (c Challenge, err error) {
	const fields = "c.user_id,c.version,c.provider,c.kind,c.secret"
	const valid = "c.token_hash=$1 AND c.version=u.factor_version AND c.user_id=u.id AND NOT u.suspended AND c.attempts<5 AND c.expires_at>now()"
	query := "SELECT " + fields + " FROM login_challenges c,users u WHERE " + valid
	if attempt {
		query = "UPDATE login_challenges c SET attempts=attempts+1 FROM users u WHERE " + valid + " RETURNING " + fields
	}
	err = s.pool.QueryRow(ctx, query, hash).Scan(&c.UserID, &c.Version, &c.Provider, &c.Kind, &c.Secret)
	return
}

func (s *Store) CancelChallenge(ctx context.Context, hash string) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM login_challenges WHERE token_hash=$1", hash)
	return err
}

// CompleteLogin binds session and browser trust to the same factor generation.
// One challenge can create only one session, even across API replicas.
func (s *Store) CompleteLogin(ctx context.Context, c Challenge, hash, token, trustHash, device, peer string, trustDays int, expires time.Time, step int64) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE users SET last_login=now(),last_provider=$3 WHERE id=$1 AND factor_version=$2 AND NOT suspended`, c.UserID, c.Version, c.Provider)
		if err != nil {
			return err
		}
		if ct.RowsAffected() != 1 {
			return ErrNotFound
		}
		if hash != "" {
			ct, err := tx.Exec(ctx, `DELETE FROM login_challenges WHERE token_hash=$1 AND user_id=$2 AND version=$3 AND expires_at>now()`, hash, c.UserID, c.Version)
			if err != nil {
				return err
			}
			if ct.RowsAffected() != 1 {
				return ErrNotFound
			}
			if c.Kind == "setup" || c.Kind == "recovery" {
				err = tx.QueryRow(ctx, `UPDATE users SET totp_secret=$1,two_factor_enabled=true,factor_version=factor_version+1,last_totp_step=$2
          WHERE id=$3 AND factor_version=$4 AND (($5 AND two_factor_enabled) OR (NOT $5 AND NOT two_factor_enabled AND NOT email_otp_enabled)) RETURNING factor_version`, c.Secret, step, c.UserID, c.Version, c.Kind == "recovery").Scan(&c.Version)
				if err != nil {
					return err
				}
			} else if c.Kind == "totp" {
				ct, err = tx.Exec(ctx, `UPDATE users SET last_totp_step=$1 WHERE id=$2 AND factor_version=$3 AND last_totp_step<$1`, step, c.UserID, c.Version)
				if err != nil {
					return err
				}
				if ct.RowsAffected() != 1 {
					return ErrNotFound
				}
			}
		}
		var browserID *string
		if trustHash != "" {
			var id string
			if hash != "" {
				err := tx.QueryRow(ctx, `INSERT INTO trusted_browsers(token_hash,user_id,version,expires_at,device,peer,last_login,trusted_at)
                    VALUES($1,$2,$3,now()+make_interval(days=>$6),$4,$5,now(),now()) RETURNING public_id::text`,
					trustHash, c.UserID, c.Version, device, peer, trustDays).Scan(&id)
				if err != nil {
					return err
				}
			} else {
				// Check trust again under a row lock so revocation cannot race a login.
				err := tx.QueryRow(ctx, `UPDATE trusted_browsers SET device=$4,peer=$5,last_login=now()
                    WHERE token_hash=$1 AND user_id=$2 AND version=$3 AND expires_at>now() RETURNING public_id::text`,
					trustHash, c.UserID, c.Version, device, peer).Scan(&id)
				if err != nil {
					return err
				}
			}
			browserID = &id
		} else if hash == "" && c.Kind != "password" {
			return ErrNotFound
		}
		ct, err = tx.Exec(ctx, `INSERT INTO sessions(token,user_id,expires_at,factor_version,verified,browser_id,device,peer,confirmed_at)
     SELECT $1,id,$3,factor_version,$5,$6,$7,$8,CASE WHEN $9 THEN now() END FROM users WHERE id=$2 AND factor_version=$4`, token, c.UserID, expires, c.Version, c.Kind != "password", browserID, device, peer, hash != "" || c.Kind == "password")
		if err != nil {
			return err
		}
		if ct.RowsAffected() != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Store) ResetFactors(ctx context.Context, id string) error {
	_, err := s.pool.Exec(ctx, "UPDATE users SET totp_secret=NULL,two_factor_enabled=false,email_otp_enabled=false,factor_version=factor_version+1,last_totp_step=-1 WHERE id=$1", id)
	return err
}
