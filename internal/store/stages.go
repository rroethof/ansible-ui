package store

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/rroethof/ansible-ui/internal/model"
)

// The advance and queue insertion commit together. An old browser tab
// cannot consume the next gate, even if its HTTP request is replayed.
func claimBatch(ctx context.Context, tx pgx.Tx, r *model.Run) error {
	wr, i := r.Stage, r.WorkflowStep
	step := &wr.Steps[i]
	step.Status = model.StatusRunning
	step.RunID = r.ID
	steps := marshalJSON(wr.Steps, "[]")
	if i == 0 {
		_, err := tx.Exec(ctx, `INSERT INTO workflow_runs(id,workflow_id,project_id,name,triggered_by,status,steps,started_at)
 VALUES($1,NULLIF($2,''),$3,$4,$5,'running',$6,now())`, wr.ID, wr.WorkflowID, wr.ProjectID, wr.Name, wr.TriggeredBy, steps)
		return err
	}
	ct, err := tx.Exec(ctx, `UPDATE workflow_runs SET status='running', steps=$2
 WHERE id=$1 AND status='paused' AND steps->($3::int)->>'status'='pending'
 AND steps->($3::int-1)->>'status'='success' AND now()<$4`, wr.ID, steps, i, step.Batch.Deadline)
	if err != nil {
		return err
	}
	if ct.RowsAffected() != 1 {
		return errors.New("batch already consumed or expired")
	}
	return nil
}

func (s *Store) SaveBatch(ctx context.Context, wr *model.WorkflowRun, i int, prior string) bool {
	ct, err := s.pool.Exec(ctx, `UPDATE workflow_runs SET status=$2,steps=$3,
 finished_at=CASE WHEN $2='paused' THEN NULL ELSE now() END
 WHERE id=$1 AND status=$4 AND steps->($5::int)->>'runId'=$6`,
		wr.ID, wr.Status, marshalJSON(wr.Steps, "[]"), prior, i, wr.Steps[i].RunID)
	return err == nil && ct.RowsAffected() == 1
}

func (s *Store) ActiveStages(ctx context.Context) ([]*model.WorkflowRun, error) {
	rows, err := s.pool.Query(ctx, wfRunSelect+` WHERE wr.status IN ('running','paused') AND wr.steps->0->'batch' IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.WorkflowRun
	for rows.Next() {
		r, err := scanWorkflowRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
