package store

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rroethof/ansible-ui/internal/model"
)

type occurrenceKey struct{}

func WithSchedule(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, occurrenceKey{}, id)
}
func scheduleID(ctx context.Context) string { id, _ := ctx.Value(occurrenceKey{}).(string); return id }

func (s *Store) Overlap(ctx context.Context, id string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM (
 SELECT id,created_at FROM runs WHERE schedule_id=$1 AND workflow_run_id IS NULL AND status IN ('queued','awaiting','pending','running')
 UNION ALL SELECT id,created_at FROM workflow_runs WHERE schedule_id=$1 AND status='running'
 ) previous ORDER BY created_at DESC`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
func (s *Store) SkipOccurrence(ctx context.Context, id, previous string) error {
	_, err := s.pool.Exec(ctx, `UPDATE schedules SET blocked_by=$2,skipped_at=now() WHERE id=$1`, id, previous)
	return err
}

type QueueItem struct {
	ID         string    `json:"id"`
	Project    string    `json:"project"`
	Schedule   string    `json:"schedule"`
	ScheduleID string    `json:"scheduleId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	Created    time.Time `json:"created"`
	Workflow   bool      `json:"workflow"`
	Protected  bool      `json:"protected"`
}

func (s *Store) ResumeQueue(ctx context.Context) ([]QueueItem, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id,p.name,COALESCE(NULLIF(s.name,''),NULLIF(s.id,''),NULLIF(COALESCE(w.schedule_id,r.schedule_id),''),''),COALESCE(w.schedule_id,r.schedule_id),r.name,r.status,r.created_at,r.workflow_run_id IS NOT NULL,r.approval_required
 FROM runs r JOIN projects p ON p.id=r.project_id LEFT JOIN workflow_runs w ON w.id=r.workflow_run_id
 LEFT JOIN schedules s ON s.id=COALESCE(w.schedule_id,r.schedule_id)
 WHERE r.status IN ('queued','awaiting') ORDER BY p.name,p.id,4,r.created_at`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[QueueItem])
}

var ErrQueueChanged = errors.New("queue changed or run protected")

// Cancel only unclaimed jobs. Workflow waves are replaced as one unit and
// only while all their steps are still queued. Approval decisions survive.
func (s *Store) CancelWaiting(ctx context.Context, id, schedule, actor, reason string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if schedule == "" {
		var paused string
		if err = tx.QueryRow(ctx, "SELECT value FROM app_settings WHERE key='maintenance' FOR UPDATE").Scan(&paused); err != nil {
			return err
		}
		if paused != "true" {
			return ErrQueueChanged
		}
	}
	var count int
	err = tx.QueryRow(ctx, `WITH changed AS (UPDATE runs SET status='canceled',finished_at=now(),launch_envelope=NULL
 WHERE id=$1 AND workflow_run_id IS NULL AND status='queued' AND NOT approval_required AND ($2='' OR schedule_id=$2) RETURNING id) SELECT count(*) FROM changed`, id, schedule).Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 && schedule != "" {
		var steps []model.WorkflowRunStep
		if err = tx.QueryRow(ctx, `SELECT steps FROM workflow_runs WHERE id=$1 AND schedule_id=$2 AND status='running' FOR UPDATE`, id, schedule).Scan(&steps); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrQueueChanged
			}
			return err
		}
		ct, err := tx.Exec(ctx, `UPDATE runs SET status='canceled',finished_at=now(),launch_envelope=NULL WHERE workflow_run_id=$1 AND status='queued' AND NOT approval_required`, id)
		if err != nil {
			return err
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM runs WHERE workflow_run_id=$1", id).Scan(&count); err != nil {
			return err
		}
		if count == 0 || int64(count) != ct.RowsAffected() {
			return ErrQueueChanged
		}
		for i := range steps {
			if steps[i].Status == "running" || steps[i].Status == "pending" {
				steps[i].Status = "skipped"
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE workflow_runs SET status='canceled',finished_at=now(),steps=$2 WHERE id=$1`, id, marshalJSON(steps, "[]")); err != nil {
			return err
		}
	}
	if count == 0 {
		return ErrQueueChanged
	}
	action := "maintenance.canceled"
	if schedule != "" {
		action = "schedule.superseded"
	}
	a := model.Activity{ID: NewID("act"), Actor: actor, Target: id, Action: action, Detail: reason, Correlation: id}
	sanitizeEvent(&a)
	_, err = tx.Exec(ctx, `INSERT INTO activity(id,actor,action,target,detail,result,correlation_id,project_id) VALUES($1,$2,$3,$4,$5,'success',$4,COALESCE((SELECT project_id FROM runs WHERE id=$4),(SELECT project_id FROM workflow_runs WHERE id=$4),''))`, a.ID, a.Actor, a.Action, a.Target, a.Detail)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type DispatchStatus struct {
	Paused bool   `json:"paused"`
	Reason string `json:"reason,omitempty"`
	Until  string `json:"until,omitempty"`
}

func (s *Store) DispatchStatus(ctx context.Context) (DispatchStatus, error) {
	var d DispatchStatus
	err := s.pool.QueryRow(ctx, `SELECT value<>'false',COALESCE((SELECT value FROM app_settings WHERE key='maintenance.reason'),''),COALESCE((SELECT value FROM app_settings WHERE key='maintenance.until'),'') FROM app_settings WHERE key='maintenance'`).Scan(&d.Paused, &d.Reason, &d.Until)
	return d, err
}
func (s *Store) SetDispatch(ctx context.Context, d DispatchStatus) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO app_settings(key,value) VALUES ('maintenance',$1),('maintenance.reason',$2),('maintenance.until',$3) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, strconv.FormatBool(d.Paused), d.Reason, d.Until)
	return err
}
