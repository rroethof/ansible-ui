package store

import (
	"context"
	"github.com/rroethof/ansible-ui/internal/model"
)

func (s *Store) SetDisplayName(ctx context.Context, id, name string) error {
	_, err := s.pool.Exec(ctx, "UPDATE users SET display_name=$2 WHERE id=$1", id, name)
	return err
}

func (s *Store) CanLaunchAs(ctx context.Context, id, project, capability string) bool {
	var role string
	if s.pool.QueryRow(ctx, "SELECT role FROM users WHERE id=$1 AND NOT suspended", id).Scan(&role) != nil {
		return false
	}
	if role == model.RoleAdmin {
		return true
	}
	grants, err := s.Grants(ctx, id)
	if err != nil {
		return false
	}
	for _, c := range grants[project].Caps {
		if c == capability {
			return true
		}
	}
	return false
}

// Only the encrypted envelope retains this stamp. Exclude repository sync
// timestamps and inventory lookup counters which change on ordinary reads.
func (s *Store) ApprovalStamp(ctx context.Context, r *model.Run, inv string) (string, error) {
	var stamp string
	err := s.pool.QueryRow(ctx, `SELECT jsonb_build_array(t.updated_at,p.updated_at,p.repository_id,p.sub_path,
 repo.git_url,repo.branch,repo.credential_id,i.updated_at,e.updated_at)::text
 FROM templates t JOIN projects p ON t.project_id=p.id
 JOIN repositories repo ON repo.id=p.repository_id
 LEFT JOIN inventories i ON i.id=$3 AND i.project_id=p.id
 LEFT JOIN environments e ON e.id=$4
 WHERE t.id=$1 AND p.id=$2 AND ($3='' OR i.id IS NOT NULL)
 AND ($4::text IS NULL OR e.id IS NOT NULL)`, r.TemplateID, r.ProjectID, inv, r.EnvironmentID).Scan(&stamp)
	return stamp, err
}

// Exactly one reviewer or expiry worker can consume an awaiting request.
func (s *Store) Decide(ctx context.Context, r *model.Run, approve bool, message string) bool {
	status := model.StatusCanceled
	if approve {
		status = model.StatusQueued
	}
	ct, err := s.pool.Exec(ctx, `UPDATE runs SET status=$2,launch_source=$3,
 launch_envelope=CASE WHEN $4 THEN launch_envelope END,
 finished_at=CASE WHEN NOT $4 THEN now() END,
 output=CASE WHEN $4 THEN output ELSE $5 END
 WHERE id=$1 AND status='awaiting' AND finished_at IS NULL
 AND (NOT $4 OR launch_source->'approval'->>'expires' IS NULL OR
 (launch_source->'approval'->>'expires')::timestamptz>now())`, r.ID, status, r.Source, approve, []byte(message+"\r\n"))
	if err != nil || ct.RowsAffected() != 1 {
		return false
	}
	r.Status = status
	return true
}

func (s *Store) ExpiredApprovals(ctx context.Context) ([]*model.Run, error) {
	rows, err := s.pool.Query(ctx, runSelect+` WHERE r.status='awaiting' AND (r.launch_source->'approval'->>'expires')::timestamptz<=now() LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var runs []*model.Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return runs, rows.Err()
}
