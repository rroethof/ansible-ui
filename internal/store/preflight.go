package store

import (
	"context"
	"time"
)

type RecoveryCheck struct {
	Kind     string    `json:"kind"`
	Version  string    `json:"version"`
	Outcome  string    `json:"outcome"`
	Actor    string    `json:"actor"`
	Observed time.Time `json:"observedAt"`
	Recorded time.Time `json:"recordedAt"`
}

func (s *Store) RecordRecovery(ctx context.Context, c *RecoveryCheck) error {
	return s.pool.QueryRow(ctx, `INSERT INTO recovery_checks(kind,version,outcome,actor,observed_at)
 VALUES($1,$2,$3,$4,$5) RETURNING recorded_at`, c.Kind, c.Version, c.Outcome, c.Actor, c.Observed).Scan(&c.Recorded)
}

// Include the most recent success even if a later attempt failed.
func (s *Store) RecoveryChecks(ctx context.Context) ([]RecoveryCheck, error) {
	rows, err := s.pool.Query(ctx, `SELECT kind,version,outcome,actor,observed_at,recorded_at
 FROM (SELECT *,row_number() OVER(PARTITION BY kind ORDER BY observed_at DESC,id DESC) AS latest,
 row_number() OVER(PARTITION BY kind,outcome ORDER BY observed_at DESC,id DESC) AS result_rank
 FROM recovery_checks) c WHERE latest=1 OR (outcome='passed' AND result_rank=1)
 ORDER BY observed_at DESC,id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	checks := []RecoveryCheck{}
	for rows.Next() {
		var c RecoveryCheck
		if err := rows.Scan(&c.Kind, &c.Version, &c.Outcome, &c.Actor, &c.Observed, &c.Recorded); err != nil {
			return nil, err
		}
		checks = append(checks, c)
	}
	return checks, rows.Err()
}

type DueSchedule struct {
	Name string     `json:"name"`
	Next *time.Time `json:"next"`
}
type UpgradeWork struct {
	Active      int   `json:"active"`
	Queued      int   `json:"queued"`
	Awaiting    int   `json:"awaiting"`
	Workflows   int   `json:"workflows"`
	PausedPlans int   `json:"pausedPlans"`
	Paused      *bool `json:"paused"`
}

func (s *Store) UpgradeWork(ctx context.Context) (*UpgradeWork, error) {
	var work UpgradeWork
	err := s.pool.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status IN ('pending','running')),
 count(*) FILTER(WHERE status='queued'),count(*) FILTER(WHERE status='awaiting'),
 (SELECT count(*) FROM workflow_runs WHERE status='running'),
 (SELECT count(*) FROM workflow_runs WHERE status='paused'),
 (SELECT value='true' FROM app_settings WHERE key='maintenance' AND value IN ('true','false')) FROM runs`).
		Scan(&work.Active, &work.Queued, &work.Awaiting, &work.Workflows, &work.PausedPlans, &work.Paused)
	if err != nil {
		return nil, err
	}
	return &work, nil
}

func (s *Store) UpgradeSchedules(ctx context.Context) ([]DueSchedule, error) {
	rows, err := s.pool.Query(ctx, `SELECT coalesce(nullif(name,''),id),next_run_at FROM schedules
 WHERE active ORDER BY next_run_at NULLS FIRST,id LIMIT 10`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	due := []DueSchedule{}
	for rows.Next() {
		var d DueSchedule
		if err := rows.Scan(&d.Name, &d.Next); err != nil {
			return nil, err
		}
		due = append(due, d)
	}
	return due, rows.Err()
}
