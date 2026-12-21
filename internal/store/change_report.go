package store

import (
	"context"
	"time"
)

// Select evidence explicitly. Never load logs, extra variables or approval reasons.
type ReportRun struct {
	ID, Revision, Reference, Approver, Status string
	Step                                      int
	Finished                                  *time.Time
	HasOutput                                 bool
}

func (s *Store) ReportRuns(ctx context.Context, project, plan string) (map[string]ReportRun, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id,r.workflow_step,r.commit_hash,r.status,r.finished_at,
 COALESCE(octet_length(r.output)>0,false),
 COALESCE(r.launch_source->'approval'->>'reference',''),
 COALESCE((SELECT a.actor FROM activity a WHERE a.project_id=r.project_id AND a.correlation_id=r.id AND a.action='run.approved' AND a.result='success' ORDER BY a.created_at DESC LIMIT 1),
 CASE WHEN r.status NOT IN ('canceled','awaiting') THEN r.launch_source->'approval'->>'reviewer' END,'')
 FROM runs r WHERE r.project_id=$1 AND r.workflow_run_id=$2 AND ($3::text[] IS NULL OR r.project_id=ANY($3))`, project, plan, VisibleIDs(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := map[string]ReportRun{}
	for rows.Next() {
		var v ReportRun
		if err := rows.Scan(&v.ID, &v.Step, &v.Revision, &v.Status, &v.Finished, &v.HasOutput, &v.Reference, &v.Approver); err != nil {
			return nil, err
		}
		runs[v.ID] = v
	}
	return runs, rows.Err()
}
