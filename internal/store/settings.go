package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// GetSetting returns an app setting value and whether it was set.
func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var v string
	err := s.pool.QueryRow(ctx, `SELECT value FROM app_settings WHERE key=$1`, key).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return v, true, nil
}

// SetSetting upserts an app setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO app_settings (key, value) VALUES ($1,$2)
		ON CONFLICT (key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// SaveGalaxySettings switches credentials, source and policy together.
func (s *Store) SaveGalaxySettings(ctx context.Context, values map[string]string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('galaxy.settings'))"); err != nil {
		return err
	}
	if _, replace := values["galaxy.token"]; !replace {
		var old string
		if err = tx.QueryRow(ctx, "SELECT COALESCE((SELECT value FROM app_settings WHERE key='galaxy.server_url'),'')").Scan(&old); err != nil {
			return err
		}
		if old != values["galaxy.server_url"] {
			return errors.New("cannot reuse credentials across Galaxy sources")
		}
	}
	for _, key := range []string{"galaxy.server_url", "galaxy.token", "galaxy.cli_args", "galaxy.policy"} {
		if v, ok := values[key]; ok {
			if _, err = tx.Exec(ctx, "INSERT INTO app_settings(key,value) VALUES ($1,$2) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, v); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) ClaimGalaxyRefresh(ctx context.Context, id, stamp string) bool {
	result, err := s.pool.Exec(ctx, `INSERT INTO app_settings(key,value) VALUES ($1,$2)
 ON CONFLICT(key) DO UPDATE SET value=excluded.value WHERE app_settings.value<excluded.value
 AND NOT EXISTS (SELECT 1 FROM runs WHERE project_id=$3 AND name IN ('Galaxy refresh','Galaxy warm') AND status IN ('queued','running'))`, "galaxy.refresh."+id, stamp, id)
	return err == nil && result.RowsAffected() == 1
}

// Read provider and token in a single snapshot, even during a settings update.
func (s *Store) GalaxySettings(ctx context.Context) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT key,value FROM app_settings WHERE key IN ('galaxy.server_url','galaxy.token','galaxy.cli_args','galaxy.policy')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := map[string]string{}
	for rows.Next() {
		var k, v string
		if e := rows.Scan(&k, &v); e != nil {
			return nil, e
		}
		values[k] = v
	}
	return values, rows.Err()
}

// Remove only the completed one-shot schedule. Preserve concurrent edits.
func (s *Store) CompleteGalaxyWarmup(ctx context.Context, id, run string) bool {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false
	}
	defer tx.Rollback(ctx)
	result, err := tx.Exec(ctx, `UPDATE app_settings SET value=(value::jsonb #- ARRAY['schedules',$1::text])::text
 WHERE key='galaxy.policy' AND (value::jsonb -> 'schedules' ->> $1::text)='@warm'`, id)
	if err != nil || result.RowsAffected() != 1 {
		return false
	}
	result, err = tx.Exec(ctx, "DELETE FROM app_settings WHERE key=$1 AND value=$2", "galaxy.warming."+id, run)
	return err == nil && result.RowsAffected() == 1 && tx.Commit(ctx) == nil
}
