package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/rroethof/ansible-ui/internal/store"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/runnerclient"
)

type inventoryGroup = store.Membership

type inventoryHostsResult struct {
	State       string           `json:"state,omitempty"`
	Groups      []inventoryGroup `json:"groups"`
	Hosts       []string         `json:"hosts"` // every distinct host, sorted
	Total       int              `json:"total"`
	Unsupported bool             `json:"unsupported,omitempty"`
	Message     string           `json:"message,omitempty"`
}

// invResolveParams returns the runner working dir + inventory arg for resolving
// an inventory's hosts (used by ping/monitoring). Static inventories return
// their content as inline+filename to materialise; cloud/url aren't supported.
func (s *Server) invResolveParams(ctx context.Context, inv *model.Inventory) (dir, invArg, inline, filename string, supported bool) {
	proj, err := s.store.GetProject(ctx, inv.ProjectID)
	if err != nil {
		return "", "", "", "", false
	}
	dir = s.projectDir(proj)
	switch inv.Type {
	case model.InventoryStatic:
		return dir, "", inv.Content, ".aui-inv-mon-" + inv.ID, true
	case model.InventoryFile:
		return dir, inv.Content, "", "", true
	case model.InventoryDynamic:
		s.enableInventoryScript(proj, inv.Content)
		return dir, inv.Content, "", "", true
	}
	return dir, "", "", "", false
}

// handleInventoryHosts resolves an inventory's groups + hosts via the runner's
// ansible-inventory, so the operator can preview exactly what a run would target.
func (s *Server) handleInventoryHosts(w http.ResponseWriter, r *http.Request) {
	inv, err := s.store.GetInventory(r.Context(), r.PathValue("id"))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	proj, err := s.store.GetProject(r.Context(), inv.ProjectID)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	dir := s.projectDir(proj)

	spec := model.InventoryListSpec{Dir: dir}
	previewName := ".aui-inv-preview-" + inv.ID
	switch inv.Type {
	case model.InventoryStatic:
		spec.InlineContent = inv.Content
		spec.Filename = previewName
	case model.InventoryFile:
		spec.InventoryArg = inv.Content
	case model.InventoryDynamic:
		spec.InventoryArg = inv.Content
		// A dynamic inventory is an executable script; ensure it can be invoked.
		s.enableInventoryScript(proj, inv.Content)
	default: // cloud, url — need provider creds / a fetch; not previewed live yet.
		writeJSON(w, http.StatusOK, inventoryHostsResult{
			Unsupported: true,
			Message:     "Live preview isn't available for " + inv.Type + " inventories yet — they resolve at run time.",
		})
		return
	}

	s.writeInventoryHosts(w, r, spec, inv)
}

// Match launchRun's explicit default. Do not guess hosts from another inventory.
func (s *Server) handleProjectInventoryHosts(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.requireProjectCap(w, r, id, model.CapView) {
		return
	}
	proj, err := s.store.GetProject(r.Context(), id)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	dir := s.projectDir(proj)
	if _, err := os.Stat(filepath.Join(dir, "inventory.ini")); err != nil {
		writeJSON(w, http.StatusOK, inventoryHostsResult{Unsupported: true, Message: "No inventory.ini available. Select an inventory or enter a limit manually."})
		return
	}
	s.writeInventoryHosts(w, r, model.InventoryListSpec{Dir: dir, InventoryArg: "inventory.ini"}, nil)
}

func (s *Server) writeInventoryHosts(w http.ResponseWriter, r *http.Request, spec model.InventoryListSpec, inv *model.Inventory) {
	w.Header().Set("Cache-Control", "private, no-store")
	at := time.Now()
	res, err := runnerclient.ListInventory(r.Context(), s.cfg.RunnerHTTP, spec)
	var out inventoryHostsResult
	state := "failed"
	if err == nil && res.Error == "" {
		out, err = parseAnsibleInventory(res.JSON)
		if err == nil {
			state = "complete"
			if res.Incomplete {
				state = "incomplete"
			} else if out.Total == 0 {
				state = "empty"
			}
		} else {
			state = "incomplete"
		}
	}
	if inv != nil {
		recorded, e := s.store.RecordResolution(r.Context(), inv, at, state, out.Total, out.Groups)
		if e != nil {
			s.handleStoreErr(w, e)
			return
		}
		if recorded == "stale" {
			writeErr(w, 409, "Inventory changed. Refresh again.")
			return
		}
		state = recorded
	}
	if state == "failed" {
		writeErr(w, 400, "Inventory resolution failed. Check the source and runner.")
		return
	}
	if state == "incomplete" && err != nil {
		writeErr(w, 400, "Incomplete inventory response. Check the source.")
		return
	}
	out.State = state
	writeJSON(w, http.StatusOK, out)
}

// parseAnsibleInventory turns `ansible-inventory --list` JSON into a flat
// groups+hosts view. The top level is a map of group name → {hosts, children};
// "_meta" holds hostvars and is skipped.
func parseAnsibleInventory(raw string) (inventoryHostsResult, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		return inventoryHostsResult{}, err
	}
	if doc == nil {
		return inventoryHostsResult{}, errors.New("invalid inventory")
	}
	hostSet := map[string]struct{}{}
	groups := []inventoryGroup{}
	for name, body := range doc {
		if name == "_meta" {
			continue
		}
		var g struct {
			Hosts    []string `json:"hosts"`
			Children []string `json:"children"`
		}
		if name == "" || strings.ContainsRune(name, 0) || string(body) == "null" || json.Unmarshal(body, &g) != nil {
			return inventoryHostsResult{}, errors.New("invalid group")
		}
		for _, names := range [][]string{g.Hosts, g.Children} {
			for _, id := range names {
				if strings.TrimSpace(id) == "" || strings.ContainsRune(id, 0) {
					return inventoryHostsResult{}, errors.New("invalid identifier")
				}
			}
			sort.Strings(names)
		}
		if g.Hosts == nil {
			g.Hosts = []string{}
		}
		// "all" is the implicit root — keep it only if it directly lists hosts.
		if name == "all" && len(g.Hosts) == 0 {
			continue
		}
		for _, h := range g.Hosts {
			hostSet[h] = struct{}{}
		}
		groups = append(groups, inventoryGroup{Name: name, Hosts: g.Hosts, Children: g.Children})
	}
	// Ansible can emit an implicit ungrouped child with no group body.
	for _, group := range groups {
		for _, child := range group.Children {
			if _, ok := doc[child]; !ok && child != "ungrouped" {
				return inventoryHostsResult{}, errors.New("missing group")
			}
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	hosts := make([]string, 0, len(hostSet))
	for h := range hostSet {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	return inventoryHostsResult{Groups: groups, Hosts: hosts, Total: len(hosts)}, nil
}

func (s *Server) enableInventoryScript(p *model.Project, name string) {
	path, err := projectPath(name)
	if err != nil || path == "." {
		return
	}
	root, err := s.openProjectRoot(p)
	if err != nil {
		return
	}
	defer root.Close()
	if info, err := root.Stat(path); err == nil && info.Mode().IsRegular() {
		_ = root.Chmod(path, 0755)
	}
}
