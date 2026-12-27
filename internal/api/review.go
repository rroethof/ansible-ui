package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/runnerclient"
)

type launchReview struct {
	Reason        string `json:"reason"`
	Reference     string `json:"reference"`
	OfflineGalaxy bool   `json:"offlineGalaxy"`
	RefreshGalaxy bool   `json:"refreshGalaxy"`
	From          string `json:"from"`
	Retry         bool   `json:"retry"`
	Unreachable   bool   `json:"unreachable"`
	Confirm       string `json:"confirm"`
	AcceptUnknown bool   `json:"acceptUnknown"`
}

type targetPreview struct {
	Independent   bool     `json:"independent"`
	Dynamic       bool     `json:"dynamic,omitempty"`
	Baseline      string   `json:"baseline,omitempty"`
	PreviousCount int      `json:"previousCount,omitempty"`
	Added         []string `json:"added,omitempty"`
	Inventory     string   `json:"inventory"`
	InventoryID   string   `json:"inventoryId"`
	Playbook      string   `json:"playbook"`
	Limit         string   `json:"limit"`
	Hosts         []string `json:"hosts"`
	Approval      bool     `json:"approval"`
	Ansible       bool     `json:"ansible"`
	Retry         bool     `json:"retry"`
	CanRetry      bool     `json:"canRetry"`
	Unreachable   int      `json:"unreachable"`
	Failed        int      `json:"failed"`
	Fingerprint   string   `json:"fingerprint"`
}

var finalRow = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.-]*)\s+:\s+` + recapRe.String() + `\s*$`)
var recapHeader = regexp.MustCompile(`(?m)^PLAY RECAP \*+\s*$`)

// Only the final recap is authoritative. Never infer retry targets from task lines.
func retryHosts(output []byte, expected model.RunStats) (failed, unreachable []string) {
	text := ansiRe.ReplaceAllString(string(output), "")
	headers := recapHeader.FindAllStringIndex(text, -1)
	if len(headers) != 1 || expected.Hosts == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(text[headers[0][1]:]), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := finalRow.FindStringSubmatch(line)
		if m == nil {
			if len(seen) == expected.Hosts {
				continue
			}
			return nil, nil
		}
		h := string(m[1])
		if seen[h] || h == "all" || h == "ungrouped" {
			return nil, nil
		}
		seen[h] = true
		if atoi([]byte(m[4])) > 0 {
			unreachable = append(unreachable, h)
		} else if atoi([]byte(m[5])) > 0 {
			failed = append(failed, h)
		}
	}
	if len(seen) != expected.Hosts || parseRecap(output) != expected {
		return nil, nil
	}
	return failed, unreachable
}

// A preview returns without allocating a run. Recompute the selection before
// accepting confirmation, using current access, template and inventory state.
func (s *Server) reviewTargets(w http.ResponseWriter, r *http.Request, q *launchReview, run *model.Run, t *model.Template, inventoryID, branch string) bool {
	if strings.HasSuffix(r.URL.Path, "/review") {
		if q == nil || q.Confirm != "" {
			writeErr(w, 400, "Review request required")
			return false
		}
	} else if q != nil && q.Confirm == "" {
		writeErr(w, 400, "Review confirmation required")
		return false
	}
	if q != nil {
		if q.OfflineGalaxy && q.RefreshGalaxy {
			writeErr(w, 400, "Offline cannot refresh dependencies")
			return false
		}
		run.OfflineGalaxy = q.OfflineGalaxy
		run.RefreshGalaxy = q.RefreshGalaxy
	}
	if q == nil {
		return true
	} // Existing clients and scheduled launches.
	ctx := r.Context()
	reject := func(msg string) bool { writeErr(w, 400, msg); return false }
	if !s.requireProjectCap(w, r, run.ProjectID, model.CapView) {
		return false
	}
	p := targetPreview{InventoryID: inventoryID, Playbook: run.Playbook, Limit: run.Limit, Ansible: run.App == "" || run.App == model.AppAnsible, Retry: q.Retry}
	var updated, invUpdated time.Time
	if t != nil {
		p.Approval = t.RequiresApproval
		p.Independent = t.Prompts.Independent
		updated = t.UpdatedAt

	}
	var old *model.Run
	if q.From != "" {
		var err error
		old, err = s.store.GetRun(ctx, q.From)
		if err != nil || old.ProjectID != run.ProjectID || !model.IsTerminalStatus(old.Status) {
			return reject("Original run unavailable")
		}
		if old.Source != nil && old.Source.Staged {
			return reject("Staged batches cannot be rerun. Review a new plan.")
		}
		if derefStr(old.TemplateID) != derefStr(run.TemplateID) || old.Source != nil && old.Source.TemplateID != derefStr(run.TemplateID) {
			return reject("Original template is no longer available")
		}
		if old.Check && !run.Check {
			return reject("Cannot turn a check run into a live rerun. Start a new run instead.")
		}
		if old.App != run.App && !(old.App == model.AppAnsible && run.App == "") {
			return reject("Application changed. Start a new run.")
		}
		if t != nil && p.Ansible && !t.Prompts.Limit && old.Limit != t.Limit {
			return reject("Template limit changed. Review the current template in New run.")
		}
		if t != nil && p.Ansible && !t.Prompts.Inventory && derefStr(t.InventoryID) != inventoryID && len(t.InventoryIDs) == 0 {
			return reject("Template inventory changed. Start a new run.")
		}
		if old.Source != nil && p.Ansible && old.Source.InventoryID != inventoryID {
			return reject("Original inventory required. Start a new run to change inventory.")
		}
		if p.Ansible && old.Source == nil && inventoryID == "" && q.Confirm != "" && !q.AcceptUnknown {
			return reject("Confirm the historical inventory selection")
		}
		if t != nil && p.Ansible && inventoryID == "" && (t.InventoryID != nil || len(t.InventoryIDs) > 0) {
			return reject("Select an allowed inventory")
		}
	}
	if p.Ansible {
		project, err := s.store.GetProject(ctx, run.ProjectID)
		if err != nil {
			return reject("Project unavailable")
		}
		spec := model.InventoryListSpec{Dir: s.projectDir(project), InventoryArg: "inventory.ini", Playbook: run.Playbook, Limit: run.Limit}
		p.Inventory = "Project default (inventory.ini)"
		supported := len(run.CliArgs) == 0 && run.Playbook != ""
		if app, err := s.store.GetApplication(ctx, model.AppAnsible); err == nil && len(app.Args) > 0 {
			supported = false
		}
		if inventoryID != "" {
			inv, err := s.store.GetInventory(ctx, inventoryID)
			if err != nil || inv.ProjectID != run.ProjectID {
				return reject("Selected inventory no longer available in this project")
			}
			p.Inventory = inv.Name
			p.Dynamic = inv.Type == model.InventoryDynamic || inv.Type == model.InventoryCloud || inv.Type == model.InventoryURL
			invUpdated = inv.UpdatedAt
			var ok bool
			spec.Dir, spec.InventoryArg, spec.InlineContent, spec.Filename, ok = s.invResolveParams(ctx, inv)
			supported = supported && ok
		}
		if supported {
			res, err := runnerclient.ListInventory(ctx, s.cfg.RunnerHTTP, spec)
			if err == nil && res.Error == "" && !res.Incomplete {
				p.Hosts = res.Targets
			}
		}
		if old != nil && old.Source != nil && old.Status == model.StatusFailed && old.Playbook == run.Playbook && old.Limit == run.Limit && len(p.Hosts) > 0 {
			output, err := s.store.GetRunOutput(ctx, old.ID)
			if err != nil {
				return reject("Original log unavailable")
			}
			failed, unreachable := retryHosts(output, old.Stats)
			candidates := append(slices.Clone(failed), unreachable...)
			p.CanRetry = len(candidates) > 0
			for _, host := range candidates {
				if !slices.Contains(p.Hosts, host) {
					p.CanRetry = false
				}
			}
			if p.CanRetry {
				p.Failed, p.Unreachable = len(failed), len(unreachable)
				if q.Retry {
					selected := slices.Clone(failed)
					if q.Unreachable {
						selected = append(selected, unreachable...)
					}
					slices.Sort(selected)
					if len(selected) == 0 {
						return reject("No failed hosts selected")
					}
					p.Hosts = selected
					p.Limit = strings.Join(selected, ",")
				}
			}
		}
	}
	if q.Retry && !p.CanRetry {
		return reject("Failed hosts cannot be verified against the original selection")
	}
	if len(p.Hosts) > 0 {
		var err error
		p.Baseline, p.PreviousCount, p.Added, err = s.store.AddedTargets(ctx, run, inventoryID, p.Hosts)
		if err != nil {
			return reject("Could not verify previous selection. Review again.")
		}
	}
	raw, _ := json.Marshal([]any{p, updated, invUpdated, run.ProjectID, run.TemplateID, branch, run.Tags, run.SkipTags, run.Check, run.Diff, run.Verbosity, run.EnvironmentID, q.From})
	p.Fingerprint = fmt.Sprintf("%x", sha256.Sum256(raw))
	if q.Confirm == "" {
		writeJSON(w, 200, p)
		return false
	}
	if q.Confirm != p.Fingerprint {
		return reject("Targets or launch settings changed. Review again.")
	}
	if p.Ansible {
		if len(p.Added) > 0 && !q.AcceptUnknown {
			return reject("Confirm the newly targeted hosts")
		}
		if (strings.TrimSpace(p.Limit) == "" || p.Limit == "all" || p.Limit == "*") && !q.AcceptUnknown {
			return reject("Confirm the unrestricted selection")
		}
		if p.Hosts == nil && !q.AcceptUnknown {
			return reject("Confirm the unavailable preview")
		}
		if p.Hosts != nil {
			if len(p.Hosts) == 0 {
				return reject("No target hosts match")
			}
			run.Guard = &model.TargetGuard{Hosts: p.Hosts, OriginalLimit: run.Limit, Retry: q.Retry}
			run.Limit = p.Limit
		}
	}
	return true
}
