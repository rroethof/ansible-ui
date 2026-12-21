package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rroethof/ansible-ui/internal/model"
)

type Shortcut struct {
	ID      string     `json:"id"`
	Project string     `json:"project"`
	Pinned  bool       `json:"pinned"`
	Recent  *time.Time `json:"recent,omitempty"`
}

func (s *Store) Shortcuts(ctx context.Context, u *model.User) ([]Shortcut, error) {
	rows, err := s.pool.Query(ctx, `SELECT t.id,p.name,pin.user_id IS NOT NULL,last.used
 FROM templates t JOIN projects p ON p.id=t.project_id
 LEFT JOIN task_pins pin ON pin.template_id=t.id AND pin.user_id=$1 AND t.type='task'
 LEFT JOIN (SELECT template_id,max(created_at) used FROM runs WHERE triggered_by=$2 AND template_id IS NOT NULL AND created_at >= $3 GROUP BY template_id) last ON last.template_id=t.id
 WHERE ($4::text[] IS NULL OR t.project_id=ANY($4)) AND (pin.user_id IS NOT NULL OR last.used IS NOT NULL)
 ORDER BY last.used DESC NULLS LAST,t.name`, u.ID, u.Username, u.CreatedAt, VisibleIDs(ctx))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Shortcut])
}

func (s *Store) PinTask(ctx context.Context, user, id string, pin bool) error {
	if !pin {
		_, err := s.pool.Exec(ctx, "DELETE FROM task_pins WHERE user_id=$1 AND template_id=$2", user, id)
		return err
	}
	ct, err := s.pool.Exec(ctx, `INSERT INTO task_pins(user_id,template_id)
 SELECT $1,id FROM templates WHERE id=$2 AND type='task' AND ($3::text[] IS NULL OR project_id=ANY($3))
 ON CONFLICT(user_id,template_id) DO UPDATE SET template_id=excluded.template_id`, user, id, VisibleIDs(ctx))
	if err == nil && ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

type Observation struct {
	Incident, Status                               string
	ID, ProjectID, Project, InventoryID, Inventory string
	At                                             time.Time
	Output                                         []byte
}

// Bound memory for large logs. The caller receives a gap instead of partial output.
func (s *Store) Observations(ctx context.Context, project, host, inventory string, offset int, visit func(Observation)) (bool, error) {
	var pruned bool
	ids := VisibleIDs(ctx)
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE history_pruned AND ($1='' OR id=$1) AND ($2::text[] IS NULL OR id=ANY($2)))`, project, ids).Scan(&pruned)
	if err != nil {
		return false, err
	}
	rows, err := s.pool.Query(ctx, `SELECT r.id,p.id,p.name,COALESCE(r.launch_source->>'inventoryId',''),r.inventory_name,r.finished_at,coalesce(i.id,''),r.status,
 CASE WHEN octet_length(r.output)<=8388608 THEN r.output END
 FROM runs r JOIN projects p ON p.id=r.project_id
 LEFT JOIN incidents i ON i.id=r.incident_id AND i.project_id=p.id AND i.closed_at IS NULL
 WHERE ($1='' OR p.id=$1) AND ($2::text[] IS NULL OR p.id=ANY($2))
 AND r.app='ansible' AND r.finished_at IS NOT NULL AND r.status IN ('success','failed','canceled')
 AND ($5='' OR r.launch_source->>'inventoryId'=$5)
 AND ($3='' OR position(convert_to($3,'UTF8') IN r.output)>0)
 ORDER BY r.finished_at DESC,r.id DESC LIMIT 26 OFFSET $4`, project, ids, host, offset, inventory)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var o Observation
		if err := rows.Scan(&o.ID, &o.ProjectID, &o.Project, &o.InventoryID, &o.Inventory, &o.At, &o.Incident, &o.Status, &o.Output); err != nil {
			return false, err
		}
		visit(o)
	}
	return pruned, rows.Err()
}

type Candidate struct {
	ID     string    `json:"id"`
	At     time.Time `json:"at"`
	Status string    `json:"status"`
}

func (s *Store) Candidates(ctx context.Context, run *model.Run) ([]Candidate, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,created_at,status FROM runs WHERE template_id=$1 AND project_id=$2 AND id<>$3 AND finished_at IS NOT NULL ORDER BY created_at DESC LIMIT 100`, run.TemplateID, run.ProjectID, run.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
}

func (s *Store) ComparisonOutput(ctx context.Context, id string) ([]byte, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT CASE WHEN octet_length(output)<=8388608 THEN output END FROM runs WHERE id=$1 AND ($2::text[] IS NULL OR project_id=ANY($2))`, id, VisibleIDs(ctx)).Scan(&raw)
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	return raw, err
}
