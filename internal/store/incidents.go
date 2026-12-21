package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rroethof/ansible-ui/internal/model"
)

type Incident struct {
	ID        string     `json:"id"`
	ProjectID string     `json:"projectId"`
	Project   string     `json:"project"`
	Name      string     `json:"name"`
	Origin    string     `json:"origin"`
	State     string     `json:"state"`
	Count     int        `json:"count"`
	Latest    string     `json:"latest"`
	Previous  string     `json:"previous"`
	Recovery  string     `json:"recovery"`
	First     time.Time  `json:"first"`
	Last      time.Time  `json:"last"`
	Closed    *time.Time `json:"closed,omitempty"`
	Owner     string     `json:"owner"`
	Note      string     `json:"note"`
	Reason    string     `json:"reason"`
	Revision  int        `json:"revision"`
	Verified  bool       `json:"verified"`
	Runs      []string   `json:"runs"`
	CanManage bool       `json:"canManage"`
}

func incidentAudit(ctx context.Context, tx pgx.Tx, project, id, actor, action string) error {
	_, err := tx.Exec(ctx, `INSERT INTO activity(id,actor,action,target,result,project_id,correlation_id) VALUES($1,$2,$3,$4,'success',$5,$4)`, NewID("act"), actor, "incident."+action, id, project)
	return err
}

// Serialize only completions with the same execution context. Keep variables,
// hostnames and application output out of the incident table and audit trail.
func trackIncident(ctx context.Context, tx pgx.Tx, id, status, coverage string) error {
	var project, origin, app string
	var material []byte
	err := tx.QueryRow(ctx, `SELECT r.project_id,r.app,
 CASE WHEN r.workflow_run_id IS NOT NULL THEN 'workflow' WHEN r.schedule_id<>'' THEN 'schedule' WHEN r.triggered_by='webhook' THEN 'webhook' ELSE 'manual' END,
 jsonb_build_array(r.project_id,coalesce(r.template_id,r.launch_source->>'templateId',''),r.playbook,r.app,r.action,
 r.environment_id,coalesce(r.launch_source->>'inventoryId',''),CASE WHEN coalesce(r.launch_source->>'inventoryId','')='' THEN r.inventory_name END,r.launch_source->>'branch',
 r.limit_pattern,r.tags,r.skip_tags,r.check_mode,r.cli_args,r.schedule_id,coalesce(w.workflow_id,r.workflow_run_id),
 w.schedule_id,r.workflow_step,r.triggered_by='webhook')
 FROM runs r LEFT JOIN workflow_runs w ON r.workflow_run_id=w.id WHERE r.id=$1`, id).Scan(&project, &app, &origin, &material)
	if err != nil {
		return err
	}
	if app != model.AppAnsible {
		coverage = ""
	}
	sum := sha256.Sum256(material)
	key := hex.EncodeToString(sum[:])
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE runs SET incident_key=$2,coverage=$3,finished_at=clock_timestamp() WHERE id=$1`, id, key, coverage); err != nil {
		return err
	}
	var incident string
	if status == model.StatusSuccess {
		if coverage == "" {
			return nil
		}
		err = tx.QueryRow(ctx, `UPDATE incidents i SET state='recovered',closed_at=clock_timestamp(),recovery=r.id,revision=revision+1
 FROM runs r WHERE r.id=$1 AND i.fingerprint=$2 AND i.coverage=$3 AND i.closed_at IS NULL AND r.started_at>=i.last_at RETURNING i.id`, id, key, coverage).Scan(&incident)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return incidentAudit(ctx, tx, project, incident, "system", "recovered")
	}
	err = tx.QueryRow(ctx, `INSERT INTO incidents(id,project_id,fingerprint,coverage,origin,latest,first_at,last_at,previous)
 SELECT $1,project_id,$2,$3,$4,id,finished_at,finished_at,
 (SELECT id FROM runs WHERE incident_key=$2 AND coverage=$3 AND $3<>'' AND status='success' ORDER BY finished_at DESC LIMIT 1)
 FROM runs WHERE id=$5
 ON CONFLICT(fingerprint) WHERE closed_at IS NULL DO UPDATE SET
 latest=excluded.latest,last_at=excluded.last_at,failures=incidents.failures+1,revision=incidents.revision+1,
 coverage=CASE WHEN incidents.coverage=excluded.coverage THEN incidents.coverage ELSE '' END,
 previous=CASE WHEN incidents.coverage=excluded.coverage THEN incidents.previous END
 RETURNING id`, NewID("inc"), key, coverage, origin, id).Scan(&incident)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE runs SET incident_id=$2 WHERE id=$1`, id, incident)
	return err
}

func (s *Store) Incidents(ctx context.Context, project string, closed bool, offset int, incident string) ([]Incident, error) {
	rows, err := s.pool.Query(ctx, `SELECT i.id,i.project_id,p.name,coalesce(nullif(r.name,''),r.playbook),i.origin,i.state,i.failures,
 i.latest,coalesce(i.previous,''),coalesce(i.recovery,''),i.first_at,i.last_at,i.closed_at,coalesce(u.username,''),i.note,i.reason,i.revision,i.coverage<>'',
 ARRAY(SELECT a.id FROM runs a WHERE a.incident_id=i.id AND a.project_id=i.project_id ORDER BY a.finished_at DESC)
 FROM incidents i JOIN projects p ON p.id=i.project_id JOIN runs r ON r.id=i.latest LEFT JOIN users u ON u.id=i.assignee
 WHERE ($1::text[] IS NULL OR i.project_id=ANY($1)) AND ($2='' OR i.project_id=$2) AND (i.closed_at IS NOT NULL)=$3 AND ($5='' OR i.id=$5)
 ORDER BY coalesce(i.closed_at,i.last_at) DESC,i.id LIMIT 21 OFFSET $4`, VisibleIDs(ctx), project, closed, offset, incident)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Incident{}
	for rows.Next() {
		var i Incident
		if err = rows.Scan(&i.ID, &i.ProjectID, &i.Project, &i.Name, &i.Origin, &i.State, &i.Count, &i.Latest, &i.Previous, &i.Recovery, &i.First, &i.Last, &i.Closed, &i.Owner, &i.Note, &i.Reason, &i.Revision, &i.Verified, &i.Runs); err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	return list, rows.Err()
}

var ErrIncident = errors.New("incident changed or assignee unavailable")

func (s *Store) ChangeIncident(ctx context.Context, id, project, actor, owner, note string, closeIt bool, revision int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var pid string
	if err = tx.QueryRow(ctx, `SELECT project_id FROM incidents WHERE id=$1 AND project_id=$2 AND closed_at IS NULL AND revision=$3 FOR UPDATE`, id, project, revision).Scan(&pid); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrIncident
		}
		return err
	}
	if a := AccessFor(ctx); a != nil && (!slices.Contains(a[pid].Caps, model.CapView) || !slices.Contains(a[pid].Caps, model.CapRun)) {
		return ErrNotFound
	}
	action := "acknowledged"
	if closeIt {
		if note == "" {
			return ErrIncident
		}
		action = "resolved"
		_, err = tx.Exec(ctx, `UPDATE incidents SET state='resolved',closed_at=clock_timestamp(),reason=$2,revision=revision+1 WHERE id=$1`, id, note)
	} else {
		var uid string
		if owner != "" {
			var local, mapped, visibility string
			var admin bool
			var caps []string
			err = tx.QueryRow(ctx, `SELECT u.id,u.role='admin',p.visibility,coalesce(m.role,''),coalesce(g.role,''),coalesce(c.permissions,'[]')
 FROM users u JOIN projects p ON p.id=$1 LEFT JOIN project_members m ON m.project_id=p.id AND m.user_id=u.id
 LEFT JOIN ldap_project_grants g ON g.project_id=p.id AND g.user_id=u.id LEFT JOIN custom_roles c ON c.id=m.role
 WHERE u.username=$2 AND NOT u.suspended`, pid, owner).Scan(&uid, &admin, &visibility, &local, &mapped, &caps)
			if err != nil {
				return ErrIncident
			}
			grant := ResolveGrant(admin, visibility, local, mapped, caps)
			if !slices.Contains(grant.Caps, model.CapView) || !slices.Contains(grant.Caps, model.CapRun) {
				return ErrIncident
			}
		}
		_, err = tx.Exec(ctx, `UPDATE incidents SET state='acknowledged',assignee=nullif($2,''),note=$3,revision=revision+1 WHERE id=$1`, id, uid, note)
	}
	if err != nil {
		return err
	}
	if err = incidentAudit(ctx, tx, pid, id, actor, action); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
