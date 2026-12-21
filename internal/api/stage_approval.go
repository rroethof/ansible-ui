package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/runnerclient"
)

// Only immutable fields belong in the plan digest. Run IDs and host
// outcomes change as each manual gate is consumed.
func planDigest(wr *model.WorkflowRun, revision, stamp string) string {
	parts := []any{wr.ID, wr.ProjectID, wr.WorkflowID, revision, stamp}
	for _, st := range wr.Steps {
		b := st.Batch
		if b == nil {
			return ""
		}
		if b.Port != 0 {
			parts = append(parts, b.Phase, b.Port, b.RecoveryID)
		}
		parts = append(parts, st.TemplateID, st.InventoryID, b.Fingerprint, b.Deadline.UTC(), b.Hosts)
	}
	data, _ := json.Marshal(parts)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (s *Server) stageApproval(w http.ResponseWriter, r *http.Request, p *stagePlan, run *model.Run, wr *model.WorkflowRun, i int) bool {
	ctx := r.Context()
	run.EnvironmentID = p.template.EnvironmentID
	if env := p.workflow.Steps[0].EnvironmentID; env != "" {
		run.EnvironmentID = &env
	}
	q := &launchReview{Reason: p.reason, Reference: p.reference}
	var previous *model.Approval
	if i > 0 {
		prior, err := s.store.GetRun(ctx, wr.Steps[i-1].RunID)
		if err != nil || prior.Status != model.StatusSuccess || prior.Source == nil || prior.Source.Approval == nil || prior.Source.Approval.RequesterID != currentUser(r).ID {
			writeErr(w, 403, "Only the original requester can continue with an intact approval history")
			return false
		}
		previous = prior.Source.Approval
		q.Reason, q.Reference = previous.Reason, previous.Reference
	}
	if !s.requestApproval(w, r, p.template, run, q, p.inventory) {
		return false
	}
	a := run.Approval
	a.Plan = planDigest(wr, p.Revision, run.InputStamp)
	if previous != nil {
		if previous.Plan != a.Plan || previous.ReviewerID == "" || !s.store.CanLaunchAs(ctx, previous.ReviewerID, run.ProjectID, model.CapManage) {
			writeErr(w, 409, "Plan changed or reviewer access revoked")
			return false
		}
		if time.Now().Before(previous.Expires) {
			a.ReviewerID, a.Reviewer, a.Expires = previous.ReviewerID, previous.Reviewer, previous.Expires
		}
	}
	return true
}

func (s *Server) verifyStageScope(ctx context.Context, r *model.Run, env launchEnvelope, query model.InventoryListSpec) bool {
	g := env.Spec.Guard
	if r.WorkflowRunID == nil || g.Deadline == nil || !time.Now().Before(*g.Deadline) {
		return false
	}
	wr, err := s.store.GetWorkflowRun(ctx, *r.WorkflowRunID)
	if err != nil || wr.Status != "running" || r.WorkflowStep < 0 || r.WorkflowStep >= len(wr.Steps) {
		return false
	}
	st := wr.Steps[r.WorkflowStep]
	if st.Batch == nil || st.RunID != r.ID || !slices.Equal(st.Batch.Hosts, g.Hosts) || !st.Batch.Deadline.Equal(*g.Deadline) || planDigest(wr, r.Commit, env.InputStamp) != r.Source.Approval.Plan {
		return false
	}
	var targets []string
	for _, step := range wr.Steps {
		if step.Batch == nil {
			return false
		}
		if step.Batch.Phase == "" || step.Batch.Phase == "Change" {
			targets = append(targets, step.Batch.Hosts...)
		}
	}
	slices.Sort(targets)
	query.Limit = g.OriginalLimit
	result, err := runnerclient.ListInventory(ctx, s.cfg.RunnerHTTP, query)
	if err != nil || result.Error != "" || result.Incomplete {
		return false
	}
	slices.Sort(result.Targets)
	return slices.Equal(targets, result.Targets) && time.Now().Before(*g.Deadline)
}
