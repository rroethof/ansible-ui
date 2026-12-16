package store

import "context"

type HealthStats struct {
	Samples      int     `json:"durationSamples"`
	QueueAge     float64 `json:"queueAge"`
	MeanDuration float64 `json:"meanDuration"`
	Failed       int     `json:"failedHour"`
	Overdue      int     `json:"overdue"`
}

func (s *Store) HealthStats(ctx context.Context) (h HealthStats, err error) {
	err = s.pool.QueryRow(ctx, `
 SELECT coalesce(extract(epoch from now()-min(created_at) filter(where status='queued')),0),
 coalesce(avg(extract(epoch from finished_at-started_at)) filter(where finished_at>=now()-interval '1 hour'),0),
 count(started_at) filter(where finished_at>=now()-interval '1 hour'),
 count(*) filter(where status='failed' and finished_at>=now()-interval '1 hour'),
 (select count(*) from schedules where active and next_run_at<now()-interval '1 minute')
 FROM runs WHERE status='queued' OR finished_at>=now()-interval '1 hour'`).Scan(&h.QueueAge, &h.MeanDuration, &h.Samples, &h.Failed, &h.Overdue)
	return
}

func (s *Store) Ready(ctx context.Context) error { return s.pool.Ping(ctx) }

// Apply related settings together so a partial save cannot redirect an existing token.
func (s *Store) SaveSettings(ctx context.Context, values map[string]string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for k, v := range values {
		if _, err = tx.Exec(ctx, "INSERT INTO app_settings(key,value) VALUES($1,$2) ON CONFLICT(key) DO UPDATE SET value=excluded.value", k, v); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
