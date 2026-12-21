package store

import (
	"context"
	"regexp"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

// AddActivity records an audit/activity event (best-effort; errors are ignored
// by callers so logging never breaks the main flow).
func (s *Store) AddActivity(ctx context.Context, a *model.Activity) error {
	if a.ID == "" {
		a.ID = NewID("act")
	}
	sanitizeEvent(a)
	if a.Result == "" {
		a.Result = "success"
	}
	return s.pool.QueryRow(ctx, `
		INSERT INTO activity (id, actor, action, target, detail,result,correlation_id,project_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING created_at`,
		a.ID, a.Actor, a.Action, a.Target, a.Detail, a.Result, a.Correlation, a.Project).Scan(&a.CreatedAt)
}

type ActivityFilter struct {
	Actor, Project, Action, Result, Search, Category string
	From, Until                                      *time.Time
}

// A zero limit streams the full filtered export.
func (s *Store) FilterActivity(ctx context.Context, f ActivityFilter, limit int, fn func(*model.Activity) error) error {
	rows, err := s.pool.Query(ctx, `SELECT id,actor,action,target,detail,created_at,result,correlation_id,project_id
 FROM activity WHERE ($1='' OR actor=$1) AND ($2='' OR project_id=$2)
 AND ($3='' OR action=$3) AND ($4='' OR result=$4)
 AND ($5::timestamptz IS NULL OR created_at>=$5) AND ($6::timestamptz IS NULL OR created_at<$6)
 AND ($7='' OR strpos(lower(actor||' '||CASE WHEN action IN ('syslog.updated','smtp.updated') OR (action IN ('token.created','token.revoked') AND target !~ '^tok_[0-9a-f]{16}$') THEN actor ELSE target END||' '||action||' '||correlation_id),lower($7))>0)
 AND ($8='' OR split_part(action,'.',1)=$8)
 AND ((action NOT LIKE 'incident.%' AND action <> 'change.export') OR $10::text[] IS NULL OR project_id=ANY($10)) ORDER BY created_at DESC LIMIT NULLIF($9,0)`, f.Actor, f.Project, f.Action, f.Result, f.From, f.Until, f.Search, f.Category, limit, VisibleIDs(ctx))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a model.Activity
		if err := rows.Scan(&a.ID, &a.Actor, &a.Action, &a.Target, &a.Detail, &a.CreatedAt, &a.Result, &a.Correlation, &a.Project); err != nil {
			return err
		}
		sanitizeEvent(&a)
		if err := fn(&a); err != nil {
			return err
		}
	}
	return rows.Err()
}
func (s *Store) StreamActivity(ctx context.Context, fn func(*model.Activity) error) error {
	return s.FilterActivity(ctx, ActivityFilter{}, 0, fn)
}

var tokenIDPattern = regexp.MustCompile("^tok_[0-9a-f]{16}$")

// Only explicitly safe summaries survive storage and reads of older rows.
func sanitizeEvent(a *model.Activity) {
	switch a.Action {
	case "maintenance.canceled", "schedule.skipped", "schedule.superseded", "auth.login", "auth.2faPolicy", "user.updated", "user.created", "member.set", "settings.security", "auth.trustRevoked":
	default:
		a.Detail = ""
	}
	if a.Action == "syslog.updated" || a.Action == "smtp.updated" || (a.Action == "token.created" || a.Action == "token.revoked") && !tokenIDPattern.MatchString(a.Target) {
		a.Target = a.Actor
	}
	if a.Correlation == "" {
		a.Correlation = a.ID
	}
}

// DeleteActivityOlderThan removes audit events created before now-days. days > 0.
func (s *Store) DeleteActivityOlderThan(ctx context.Context, days int) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -days)
	ct, err := s.pool.Exec(ctx, `DELETE FROM activity WHERE created_at < $1`, cutoff)
	if err != nil {
		return 0, err
	}
	return ct.RowsAffected(), nil
}
