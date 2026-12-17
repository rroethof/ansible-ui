package store

import (
	"context"
	"time"
)

type Maintenance struct {
	Paused   bool    `json:"paused"`
	Active   int64   `json:"active"`
	Queued   int64   `json:"queued"`
	Awaiting int64   `json:"awaiting"`
	Runs     int64   `json:"runs"`
	Events   int64   `json:"events"`
	Database int64   `json:"database"`
	Free     *uint64 `json:"free"`
}

// Preview uses the same creation cutoffs and exclusions as the retention sweep.
func (s *Store) Preview(ctx context.Context, runs, audit int) (Maintenance, error) {
	var m Maintenance
	now := time.Now()
	err := s.pool.QueryRow(ctx, `SELECT
 (SELECT value FROM app_settings WHERE key='maintenance') <> 'false',
 count(*) FILTER(WHERE status IN ('pending','running')),
 count(*) FILTER(WHERE status='queued'),
 count(*) FILTER(WHERE status='awaiting'),
 count(*) FILTER(WHERE $1 AND status NOT IN ('running','pending','queued','awaiting') AND created_at<$2),
 CASE WHEN $3 THEN (SELECT count(*) FROM activity WHERE created_at<$4)
 + (SELECT count(*) FROM notification_log WHERE created_at<$4)
 + (SELECT count(*) FROM secret_access_log WHERE created_at<$4) ELSE 0 END,
 pg_database_size(current_database()) FROM runs`, runs > 0, now.AddDate(0, 0, -runs), audit > 0, now.AddDate(0, 0, -audit)).Scan(&m.Paused, &m.Active, &m.Queued, &m.Awaiting, &m.Runs, &m.Events, &m.Database)
	return m, err
}
