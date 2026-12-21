package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/runnerclient"
	"github.com/rroethof/ansible-ui/internal/store"
)

type stagePlan struct {
	Recovery          map[string]string `json:"recovery,omitempty"`
	InventoryName     string            `json:"inventoryName"`
	Limit             string            `json:"limit"`
	Independent       bool              `json:"independent"`
	reason, reference string
	Hosts             []string `json:"hosts"`
	Fingerprint       string   `json:"fingerprint"`
	Revision          string   `json:"revision,omitempty"`
	template          *model.Template
	workflow          *model.Workflow
	inventory         string
}

func (s *Server) stagePlan(w http.ResponseWriter, r *http.Request, id, templateID string) *stagePlan {
	ctx := r.Context()
	var wf *model.Workflow
	var err error
	if templateID != "" {
		var task *model.Template
		task, err = s.store.GetTemplate(ctx, templateID)
		if err == nil {
			wf = &model.Workflow{ProjectID: task.ProjectID, Name: task.Name, Steps: []model.WorkflowStep{{TemplateID: templateID}}}
		}
	} else {
		wf, err = s.store.GetWorkflow(ctx, id)
	}
	if err != nil {
		s.handleStoreErr(w, err)
		return nil
	}
	if !browserUser(r) {
		writeErr(w, 403, "Sign in to review stages")
		return nil
	}
	if !s.requireProjectCap(w, r, wf.ProjectID, model.CapView) || !s.requireProjectCap(w, r, wf.ProjectID, model.CapRun) {
		return nil
	}
	deny := func(reason string) *stagePlan { writeErr(w, 409, reason); return nil }
	if len(wf.Steps) != 1 {
		return deny("Choose a workflow with one Ansible task")
	}
	st := wf.Steps[0]
	t, err := s.store.GetTemplate(ctx, st.TemplateID)
	if err != nil || t.ProjectID != wf.ProjectID || t.App != model.AppAnsible || len(t.CliArgs) > 0 || len(t.SurveyVars) > 0 || st.Parallel || st.When != "" || st.Condition == model.WFCondOnFailure || t.Type == model.TemplateTypeDeploy || t.Type == model.TemplateTypeBuild {
		return deny("Use one unconditional Ansible task in this project without survey or custom arguments")
	}
	inv := st.InventoryID
	if inv == "" {
		inv = derefStr(t.InventoryID)
	}
	if !templateInventoryAllowed(t, inv) || inv == "" && len(t.InventoryIDs) > 0 {
		return deny("Choose an allowed inventory")
	}
	env := st.EnvironmentID
	if env == "" {
		env = derefStr(t.EnvironmentID)
	}
	creds := append(slices.Clone(t.Vaults), derefStr(t.VaultCredentialID), st.VaultCredentialID)
	if !s.checkLinks(w, r, []string{inv}, env, creds) {
		return nil
	}
	p, err := s.store.GetProject(ctx, wf.ProjectID)
	if err != nil {
		return deny("Project unavailable")
	}
	if t.Prompts.Independent && (!t.RequiresApproval || p.RepositoryID == nil) {
		return deny("Independent approval needs a Git-backed project and approval enabled")
	}
	plan := &stagePlan{Limit: t.Limit, InventoryName: "inventory.ini", Independent: t.Prompts.Independent, template: t, workflow: wf, inventory: inv}
	if p.RepositoryID != nil {
		repo, err := s.store.GetRepository(ctx, *p.RepositoryID)
		if err != nil {
			return deny("Repository unavailable")
		}
		sync, err := s.syncRepository(ctx, repo)
		if err != nil || sync == nil || sync.Error != "" || sync.Commit == "" {
			return deny("Cannot verify revision")
		}
		plan.Revision = sync.Commit
	}
	spec := model.InventoryListSpec{Dir: s.projectDir(p), InventoryArg: "inventory.ini", Playbook: t.Playbook, Limit: t.Limit}
	var updated, envUpdated time.Time
	if env != "" {
		e, err := s.store.GetEnvironment(ctx, env)
		if err != nil {
			return deny("Environment unavailable")
		}
		envUpdated = e.UpdatedAt
	}
	if inv != "" {
		v, err := s.store.GetInventory(ctx, inv)
		if err != nil || v.ProjectID != p.ID {
			return deny("Inventory unavailable")
		}
		updated = v.UpdatedAt
		plan.InventoryName = v.Name
		var ok bool
		spec.Dir, spec.InventoryArg, spec.InlineContent, spec.Filename, ok = s.invResolveParams(ctx, v)
		if !ok {
			return deny("Unsupported inventory")
		}
	}
	res, err := runnerclient.ListInventory(ctx, s.cfg.RunnerHTTP, spec)
	if err != nil || res.Incomplete || res.Error != "" || len(res.Targets) < 2 || len(res.Targets) > 1000 {
		return deny("A complete preview of 2 to 1,000 hosts is required")
	}
	slices.Sort(res.Targets)
	for i, h := range res.Targets {
		if !hostPattern.MatchString(h) || h == "all" || h == "ungrouped" || i > 0 && h == res.Targets[i-1] {
			return deny("Expected unique host aliases")
		}
	}
	plan.Hosts = res.Targets
	raw, _ := json.Marshal([]any{wf.ID, wf.UpdatedAt, p.UpdatedAt, t.ID, t.UpdatedAt, inv, updated, envUpdated, plan.Hosts, plan.Revision})
	plan.Fingerprint = fmt.Sprintf("%x", sha256.Sum256(raw))
	return plan
}

// Require an exact partition. Never expand a pattern supplied by the browser.
func validPartition(hosts []string, parts [][]string) bool {
	if len(parts) < 2 || len(parts) > 100 {
		return false
	}
	var flat []string
	for _, part := range parts {
		if len(part) == 0 || len(part) > len(hosts)-len(flat) {
			return false
		}
		flat = append(flat, part...)
	}
	slices.Sort(flat)
	return slices.Equal(flat, hosts)
}

func (s *Server) stageWorkflow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Fingerprint, RequestID, Reason, Reference string
		Port                                      int
		RecoveryID                                string
		Batches                                   [][]string
		Deadline                                  time.Time
	}
	if decodeJSON(r, &in) != nil {
		writeErr(w, 400, "Invalid plan")
		return
	}
	id, tid := r.PathValue("id"), ""
	if strings.HasPrefix(r.URL.Path, "/api/templates/") {
		tid, id = id, ""
	}
	plan := s.stagePlan(w, r, id, tid)
	if plan == nil {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if plan.Revision != "" {
		tasks, e := s.store.ListTemplates(r.Context(), plan.workflow.ProjectID)
		if e != nil {
			s.handleStoreErr(w, e)
			return
		}
		plan.Recovery = map[string]string{}
		for _, task := range tasks {
			if task.ProjectID == plan.workflow.ProjectID && task.ID != plan.template.ID && task.App == model.AppAnsible && task.Type != model.TemplateTypeDeploy && task.Type != model.TemplateTypeBuild {
				plan.Recovery[task.ID] = task.Name
			}
		}
	}
	if in.Fingerprint == "" {
		writeJSON(w, 200, struct {
			*stagePlan
			RequestID string `json:"requestId"`
		}{plan, store.NewID("wfr")})
		return
	}
	if in.Fingerprint != plan.Fingerprint || !strings.HasPrefix(in.RequestID, "wfr_") || len(in.RequestID) != 20 || !hostPattern.MatchString(in.RequestID) || !validPartition(plan.Hosts, in.Batches) || !time.Now().Before(in.Deadline) {
		writeErr(w, 409, "Review a fresh plan with a future deadline and each host exactly once")
		return
	}
	if in.Port < 0 || in.Port > 65535 || in.Port != 0 && plan.Revision == "" || in.RecoveryID != "" && (in.Port == 0 || plan.Recovery[in.RecoveryID] == "") {
		writeErr(w, 409, "Choose a Git-backed check and a recovery task in this project")
		return
	}
	wf := plan.workflow
	wr := &model.WorkflowRun{ID: in.RequestID, WorkflowID: wf.ID, ProjectID: wf.ProjectID, Name: wf.Name, Status: "running", TriggeredBy: s.actor(r.Context())}
	for i, hosts := range in.Batches {
		slices.Sort(hosts)
		name := fmt.Sprintf("Batch %d", i+1)
		if i == 0 {
			name = "Pilot"
		}
		phases := []string{""}
		if in.Port != 0 {
			phases = []string{"Pre-check", "Change", "Post-check"}
		}
		for _, phase := range phases {
			label := name
			if phase != "" {
				label += " · " + phase
				if phase != "Change" {
					label += fmt.Sprintf(" · TCP %d", in.Port)
				}
			}
			wr.Steps = append(wr.Steps, model.WorkflowRunStep{Name: label, TemplateID: plan.template.ID, InventoryID: plan.inventory, Status: "pending", Batch: &model.Batch{Phase: phase, Port: in.Port, RecoveryID: in.RecoveryID, Hosts: hosts, Fingerprint: plan.Fingerprint, Deadline: in.Deadline.UTC()}})
		}
	}
	if !validLabel(in.Reference, 80) {
		writeErr(w, 400, "Invalid change reference")
		return
	}
	wr.Steps[0].Batch.Reference = strings.TrimSpace(in.Reference)
	wr.Steps[0].Batch.Revision = plan.Revision
	plan.reason, plan.reference = in.Reason, in.Reference
	s.launchBatch(w, r, plan, wr, 0)
}

func (s *Server) continueStage(w http.ResponseWriter, r *http.Request) {
	var in struct{ Previous string }
	wr, err := s.store.GetWorkflowRun(r.Context(), r.PathValue("id"))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if decodeJSON(r, &in) != nil || in.Previous == "" || wr.Status != "paused" {
		writeErr(w, 409, "No matching gate")
		return
	}
	for i, st := range wr.Steps {
		if st.Status != "pending" {
			continue
		}
		if i == 0 || wr.Steps[i-1].RunID != in.Previous || st.Batch == nil || !time.Now().Before(st.Batch.Deadline) {
			break
		}
		tid := ""
		if wr.WorkflowID == "" {
			tid = st.TemplateID
		}
		plan := s.stagePlan(w, r, wr.WorkflowID, tid)
		if plan == nil {
			return
		}
		if plan.Fingerprint != st.Batch.Fingerprint {
			writeErr(w, 409, "Targets or inputs changed. Review a new plan.")
			return
		}
		s.launchBatch(w, r, plan, wr, i)
		return
	}
	writeErr(w, 409, "Gate expired or already used")
}

func (s *Server) launchBatch(w http.ResponseWriter, r *http.Request, p *stagePlan, wr *model.WorkflowRun, i int) {
	st := p.workflow.Steps[0]
	b := wr.Steps[i].Batch
	vars := map[string]any{}
	for k, v := range p.workflow.Variables {
		vars[k] = v
	}
	ctx := r.Context()
	run := s.buildRunFromTemplate(p.template, " · "+wr.Steps[i].Name, s.actor(ctx), vars)
	run.WorkflowRunID, run.WorkflowStep, run.Stage = &wr.ID, i, wr
	run.Guard = &model.TargetGuard{Hosts: b.Hosts, OriginalLimit: run.Limit, Retry: true, Deadline: &b.Deadline, Operator: currentUser(r).ID}
	if b.Port != 0 && b.Phase != "Change" {
		run.Guard.ProbePort = b.Port

	}
	run.Limit = strings.Join(b.Hosts, ",")
	run.ExpectedRevision = p.Revision
	if p.Independent && !s.stageApproval(w, r, p, run, wr, i) {
		return
	}
	if _, err := s.launchTemplateRun(ctx, run, p.template, p.inventory, st.EnvironmentID, st.VaultCredentialID); err != nil {
		writeErr(w, 409, "Batch unavailable or already launched. Check workflow history.")
		return
	}
	s.recordActivity(withRun(ctx, run), run.TriggeredBy, "workflow.batch", wr.Name, fmt.Sprintf("workflow=%s batch=%d hosts=%d", wr.ID, i+1, len(b.Hosts)))
	writeJSON(w, 202, map[string]string{"id": wr.ID, "runId": run.ID, "status": run.Status})
}

func batchResult(b *model.Batch, out []byte, status string) bool {
	rows, _ := dailyRecap(out)
	byHost := map[string]hostResult{}
	for _, h := range rows {
		byHost[h.Host] = h
	}
	for _, name := range b.Hosts {
		h, ok := byHost[name]
		switch {
		case !ok: // No evidence of execution. Leave the host in remaining.
		case b.Port != 0 && b.Phase != "Change" && (h.Changed != 0 || h.OK != 1 || h.Skipped != 0):
			b.Failed = append(b.Failed, name)
		case h.Failed+h.Unreachable > 0:
			b.Failed = append(b.Failed, name)
		case h.OK == 0:
			b.Skipped = append(b.Skipped, name)
		default:
			b.Completed = append(b.Completed, name)
		}
	}
	return status == "success" && len(rows) == len(b.Hosts) && len(b.Completed) == len(b.Hosts) && incidentCoverage(out, parseRecap(out), status) != ""
}

func (s *Server) finishBatch(ctx context.Context, wr *model.WorkflowRun, i int, status string) {
	st := &wr.Steps[i]
	if st.Status != "running" || !model.IsTerminalStatus(status) {
		return
	}
	out, err := s.store.GetRunOutput(ctx, st.RunID)
	wr.Status = "failed"
	st.Status = "failed"
	if err != nil && err != store.ErrNotFound {
		return
	}
	if err == nil && batchResult(st.Batch, out, status) {
		st.Status = "success"
		if i+1 == len(wr.Steps) {
			wr.Status = "success"
		} else if time.Now().Before(st.Batch.Deadline) {
			wr.Status = "paused"
		}
	}
	if s.store.SaveBatch(ctx, wr, i, "running") {
		s.recordActivity(withProject(ctx, wr.ProjectID), "system", "workflow."+wr.Status, wr.Name, wr.ID)
		s.events.Publish(map[string]any{"type": "workflow", "id": wr.ID})
	}
}

// Recover terminal outcomes and expire unstarted work without launching anything.
func (s *Server) reconcileBatches(ctx context.Context) {
	runs, err := s.store.ActiveStages(ctx)
	if err != nil {
		return
	}
	for _, wr := range runs {
		for i, st := range wr.Steps {
			if st.Batch == nil {
				break
			}
			if wr.Status == "paused" && st.Status == "pending" && i > 0 && time.Now().After(st.Batch.Deadline) {
				wr.Status = "failed"
				if s.store.SaveBatch(ctx, wr, i-1, "paused") {
					s.recordActivity(withProject(ctx, wr.ProjectID), "system", "workflow.expired", wr.Name, wr.ID)
				}
				break
			}
			if st.Status != "running" {
				continue
			}
			run, err := s.store.GetRun(ctx, st.RunID)
			if err == nil && !time.Now().Before(st.Batch.Deadline) {
				switch run.Status {
				case model.StatusQueued:
					s.cancelQueued(run.ID)
					break
				case model.StatusAwaiting:
					if s.store.Decide(ctx, run, false, "Maintenance deadline passed") {
						s.approvalEvent(ctx, run, "system", "expired")
					}
				}
			}
			if err == nil {
				s.finishBatch(ctx, wr, i, run.Status)
			} else if err == store.ErrNotFound {
				s.finishBatch(ctx, wr, i, "failed")
			}
			break
		}
	}
}
