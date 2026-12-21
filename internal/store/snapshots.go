package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"slices"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

// Only the membership projection may cross the persistence boundary.
type Membership struct {
	Name     string   `json:"name"`
	Hosts    []string `json:"hosts"`
	Children []string `json:"children,omitempty"`
}
type InventoryVersion struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Total int       `json:"total"`
}
type SnapshotHistory struct {
	Status   string             `json:"status"`
	Checked  *time.Time         `json:"checked"`
	Versions []InventoryVersion `json:"versions"`
}

func (s *Store) RecordResolution(ctx context.Context, inv *model.Inventory, at time.Time, state string, total int, groups []Membership) (string, error) {
	data, err := json.Marshal(groups)
	if err != nil {
		return "", err
	}
	if state == "complete" {
		if total == 0 {
			state = "empty"
		} else if total > 10000 || len(data) > 1<<20 || len(groups) == 0 {
			state = "incomplete"
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	// Serialize writes per inventory. A slow old request must not replace a newer result.
	ct, err := tx.Exec(ctx, `UPDATE inventories SET resolution_state=$1,resolution_at=$2
 WHERE id=$3 AND project_id=$4 AND updated_at=$5 AND (resolution_at IS NULL OR resolution_at<$2)
 AND ($6::text[] IS NULL OR project_id=ANY($6))`, state, at, inv.ID, inv.ProjectID, inv.UpdatedAt, VisibleIDs(ctx))
	if err != nil {
		return "", err
	}
	if ct.RowsAffected() == 0 {
		return "stale", nil
	}
	if state == "complete" {
		_, err = tx.Exec(ctx, `INSERT INTO inventory_snapshots(id,inventory_id,project_id,captured_at,host_count,groups_data)
 SELECT $1,$2,$3,$4,$5,$6::jsonb WHERE (SELECT groups_data FROM inventory_snapshots WHERE inventory_id=$2 ORDER BY captured_at DESC LIMIT 1) IS DISTINCT FROM $6::jsonb`, NewID("snap"), inv.ID, inv.ProjectID, at, total, data)
		if err != nil {
			return "", err
		}
		_, err = tx.Exec(ctx, `DELETE FROM inventory_snapshots WHERE id IN (SELECT id FROM inventory_snapshots WHERE inventory_id=$1 ORDER BY captured_at DESC OFFSET 20)`, inv.ID)
		if err != nil {
			return "", err
		}
	}
	return state, tx.Commit(ctx)
}

func (s *Store) InventoryHistory(ctx context.Context, id string) (SnapshotHistory, error) {
	h := SnapshotHistory{Versions: []InventoryVersion{}}
	err := s.pool.QueryRow(ctx, `SELECT resolution_state,resolution_at FROM inventories WHERE id=$1 AND ($2::text[] IS NULL OR project_id=ANY($2))`, id, VisibleIDs(ctx)).Scan(&h.Status, &h.Checked)
	if err != nil {
		return h, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `SELECT id,captured_at,host_count FROM inventory_snapshots WHERE inventory_id=$1 AND ($2::text[] IS NULL OR project_id=ANY($2)) ORDER BY captured_at DESC LIMIT 20`, id, VisibleIDs(ctx))
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var v InventoryVersion
		if err = rows.Scan(&v.ID, &v.At, &v.Total); err != nil {
			return h, err
		}
		h.Versions = append(h.Versions, v)
	}
	return h, rows.Err()
}

func (s *Store) MembershipAt(ctx context.Context, id, version string) ([]Membership, error) {
	var groups []Membership
	err := s.pool.QueryRow(ctx, `SELECT groups_data FROM inventory_snapshots WHERE id=$1 AND inventory_id=$2 AND ($3::text[] IS NULL OR project_id=ANY($3))`, version, id, VisibleIDs(ctx)).Scan(&groups)
	if err != nil {
		return nil, ErrNotFound
	}
	return groups, nil
}

// Keep reviewed play targets separate from full inventory snapshots. A host
// picker refresh does not imply that the operator accepted the larger scope.
func targetHash(host string) string {
	digest := sha256.Sum256([]byte(host))
	return hex.EncodeToString(digest[:])
}
func reviewedTargets(g *model.TargetGuard) []byte {
	if g == nil || g.Retry || len(g.Hosts) == 0 || len(g.Hosts) > 10000 {
		return nil
	}
	hashes := make([]string, 0, len(g.Hosts))
	for _, host := range g.Hosts {
		hashes = append(hashes, targetHash(host))
	}
	return marshalJSON(hashes, "[]")
}

func (s *Store) AddedTargets(ctx context.Context, run *model.Run, inventory string, hosts []string) (string, int, []string, error) {
	var id string
	var hashes []string
	err := s.pool.QueryRow(ctx, `SELECT id,reviewed_targets FROM runs
 WHERE project_id=$1 AND playbook=$2 AND template_id IS NOT DISTINCT FROM $3
 AND coalesce(launch_source->>'inventoryId','')=$4 AND reviewed_targets IS NOT NULL
 AND status NOT IN ('canceled','awaiting') AND ($5::text[] IS NULL OR project_id=ANY($5))
 ORDER BY created_at DESC LIMIT 1`, run.ProjectID, run.Playbook, run.TemplateID, inventory, VisibleIDs(ctx)).Scan(&id, &hashes)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil, nil
	}
	if err != nil {
		return "", 0, nil, err
	}
	seen := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		seen[h] = true
	}
	var added []string
	for _, h := range hosts {
		if !seen[targetHash(h)] {
			added = append(added, h)
		}
	}
	slices.Sort(added)
	return id, len(hashes), added, nil
}

// HostMembership projects only the selected alias, never inventory variables
// or the names of other hosts. The oldest retained state is a baseline.
type HostMembership struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"projectId"`
	Project     string    `json:"project"`
	InventoryID string    `json:"inventoryId"`
	Inventory   string    `json:"inventory"`
	At          time.Time `json:"at"`
	Groups      []string  `json:"groups"`
	Before      []string  `json:"before"`
	Baseline    bool      `json:"baseline"`
	Gap         bool      `json:"gap"`
}

func (s *Store) HostMemberships(ctx context.Context, project, inventory, host string) ([]HostMembership, error) {
	rows, err := s.pool.Query(ctx, `SELECT v.id,p.id,p.name,i.id,i.name,v.captured_at,
 ARRAY(SELECT DISTINCT g->>'name' FROM jsonb_array_elements(v.groups_data) g
 WHERE g->'hosts' ? $4::text ORDER BY 1),
 (i.resolution_state IS DISTINCT FROM 'complete' OR count(*) OVER(PARTITION BY i.id)>=20)
 FROM inventory_snapshots v JOIN inventories i ON i.id=v.inventory_id AND i.project_id=v.project_id
 JOIN projects p ON p.id=v.project_id
 WHERE ($1='' OR p.id=$1) AND ($2::text[] IS NULL OR p.id=ANY($2)) AND ($3='' OR i.id=$3)
 ORDER BY i.id,v.captured_at,v.id`, project, VisibleIDs(ctx), inventory, host)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []HostMembership{}
	var previous HostMembership
	for rows.Next() {
		var item HostMembership
		if err := rows.Scan(&item.ID, &item.ProjectID, &item.Project, &item.InventoryID, &item.Inventory, &item.At, &item.Groups, &item.Gap); err != nil {
			return nil, err
		}
		item.Baseline = previous.InventoryID != item.InventoryID
		if !item.Baseline {
			item.Before = previous.Groups
		}
		if !slices.Equal(item.Before, item.Groups) {
			events = append(events, item)
		}
		previous = item
	}
	return events, rows.Err()
}
