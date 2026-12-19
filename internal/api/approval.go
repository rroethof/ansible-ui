package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/runnerclient"
)

func validLabel(v string, n int) bool {
	return utf8.RuneCountInString(v) <= n && strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) < 0
}

func browserUser(r *http.Request) bool {
	_, err := r.Cookie(sessionCookie)
	return err == nil && currentUser(r) != nil && !scopedToken(r.Context()) && r.Header.Get("Authorization") == ""
}

func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	if !browserUser(r) {
		writeErr(w, 403, "Sign in to edit your profile")
		return
	}
	var in struct {
		DisplayName *string `json:"displayName"`
	}
	if decodeJSON(r, &in) != nil || in.DisplayName == nil || !validLabel(*in.DisplayName, 80) {
		writeErr(w, 400, "Enter a single line of up to 80 characters")
		return
	}
	name := strings.TrimSpace(*in.DisplayName)
	if err := s.store.SetDisplayName(r.Context(), currentUser(r).ID, name); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"displayName": name})
}

func (s *Server) requestApproval(w http.ResponseWriter, r *http.Request, t *model.Template, run *model.Run, q *launchReview, inv string) bool {
	if !t.Prompts.Independent {
		return true
	}
	if !browserUser(r) || q == nil || run.Guard == nil || len(run.Guard.Hosts) == 0 || !t.RequiresApproval {
		writeErr(w, 403, "Independent approval requires an interactive review with known Ansible targets")
		return false
	}
	reason := strings.TrimSpace(q.Reason)
	if reason == "" || !validLabel(q.Reason, 240) || !validLabel(q.Reference, 80) {
		writeErr(w, 400, "Enter a short reason and optional change reference")
		return false
	}
	stamp, err := s.store.ApprovalStamp(r.Context(), run, inv)
	if err != nil {
		writeErr(w, 409, "Independent approval requires a Git-backed project and current inputs")
		return false
	}
	u := currentUser(r)
	run.InputStamp = stamp
	run.Approval = &model.Approval{RequesterID: u.ID, Requester: u.Username, Reason: reason, Reference: strings.TrimSpace(q.Reference), Count: len(run.Guard.Hosts), Expires: time.Now().UTC().Add(time.Hour)}
	return true
}

func (s *Server) validApproval(ctx context.Context, r *model.Run, env launchEnvelope) bool {
	if r.Source == nil || r.Source.Approval == nil {
		if env.InputStamp != "" {
			return false
		}
		if r.TemplateID != nil {
			t, err := s.store.GetTemplate(ctx, *r.TemplateID)
			return err == nil && !t.Prompts.Independent
		}
		return true
	}
	a := r.Source.Approval
	if !a.Expires.After(time.Now()) || a.RequesterID == a.ReviewerID || !env.GitBacked || r.Commit == "" || r.Commit != env.Spec.Revision || env.Spec.Guard == nil || len(env.Spec.Guard.Hosts) != a.Count || a.Count == 0 {
		return false
	}
	if !s.store.CanLaunchAs(ctx, a.RequesterID, r.ProjectID, model.CapRun) || !s.store.CanLaunchAs(ctx, a.RequesterID, r.ProjectID, model.CapView) || !s.store.CanLaunchAs(ctx, a.ReviewerID, r.ProjectID, model.CapManage) {
		return false
	}
	stamp, err := s.store.ApprovalStamp(ctx, r, r.Source.InventoryID)
	if err != nil || stamp != env.InputStamp {
		return false
	}
	p, err := s.store.GetProject(ctx, r.ProjectID)
	if err != nil || p.RepositoryID == nil {
		return false
	}
	repo, err := s.store.GetRepository(ctx, *p.RepositoryID)
	if err != nil {
		return false
	}
	if r.Source.Branch != "" {
		repo.Branch = r.Source.Branch
	}
	res, err := s.syncRepository(ctx, repo)
	if err != nil || res == nil || res.Error != "" || res.Commit != r.Commit {
		return false
	}
	query := model.InventoryListSpec{Dir: s.projectDir(p), InventoryArg: "inventory.ini", Playbook: r.Playbook, Limit: r.Limit}
	if r.Source.InventoryID != "" {
		inv, err := s.store.GetInventory(ctx, r.Source.InventoryID)
		if err != nil || inv.ProjectID != r.ProjectID {
			return false
		}
		var ok bool
		query.Dir, query.InventoryArg, query.InlineContent, query.Filename, ok = s.invResolveParams(ctx, inv)
		if !ok {
			return false
		}
	}
	list, err := runnerclient.ListInventory(ctx, s.cfg.RunnerHTTP, query)
	if err != nil || list.Error != "" || list.Incomplete || !slices.Equal(list.Targets, env.Spec.Guard.Hosts) {
		return false
	}
	if r.Source.Staged && !s.verifyStageScope(ctx, r, env, query) {
		return false
	}
	// A sync and target lookup can take several seconds. Re-read permissions
	// and input versions after both operations.
	latest, err := s.store.ApprovalStamp(ctx, r, r.Source.InventoryID)
	return err == nil && latest == stamp && s.store.CanLaunchAs(ctx, a.RequesterID, r.ProjectID, model.CapRun) && s.store.CanLaunchAs(ctx, a.RequesterID, r.ProjectID, model.CapView) && s.store.CanLaunchAs(ctx, a.ReviewerID, r.ProjectID, model.CapManage) && a.Expires.After(time.Now())
}

func (s *Server) approvalEvent(ctx context.Context, r *model.Run, actor, action string) {
	detail := r.App
	if r.Source != nil && r.Source.Approval != nil {
		a := r.Source.Approval
		detail = fmt.Sprintf("requester=%s reviewer=%s revision=%s inventory=%s targets=%d", a.RequesterID, a.ReviewerID, r.Commit, r.Source.InventoryID, a.Count)
		if a.Plan != "" {
			detail += " plan=" + a.Plan
		}
	}
	s.recordActivity(withRun(ctx, r), actor, "run."+action, r.Name, detail)
	s.events.Publish(map[string]any{"type": "run.updated", "run": r})
}

func (s *Server) expireApprovals(ctx context.Context) {
	runs, err := s.store.ExpiredApprovals(ctx)
	if err != nil {
		return
	}
	for _, r := range runs {
		if s.store.Decide(ctx, r, false, "Approval expired") {
			s.approvalEvent(ctx, r, "system", "expired")
		}
	}
}

func (s *Server) decideRun(w http.ResponseWriter, r *http.Request, approve bool) {
	ctx := r.Context()
	run, err := s.store.GetRun(ctx, r.PathValue("id"))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if !s.requireProjectCap(w, r, run.ProjectID, model.CapManage) {
		return
	}
	if run.Status != model.StatusAwaiting {
		writeErr(w, 409, "Run is not awaiting approval")
		return
	}
	actor := s.actor(ctx)
	action := "rejected"
	if approve {
		action = "approved"
	}
	if run.Source != nil && run.Source.Approval != nil {
		a := run.Source.Approval
		if !browserUser(r) || currentUser(r).ID == a.RequesterID {
			writeErr(w, 403, "A different signed-in project manager must decide")
			return
		}
		a.ReviewerID = currentUser(r).ID
		a.Reviewer = currentUser(r).Username
		if !time.Now().Before(a.Expires) {
			action = "expired"
		} else if approve {
			env, err := s.loadEnvelope(ctx, run.ID)
			if err != nil || !s.validApproval(ctx, run, env) {
				action = "invalidated"
			}
		}
	}
	if !s.store.Decide(ctx, run, action == "approved", "Approval "+action+" by "+actor) {
		writeErr(w, 409, "Decision unavailable or already recorded")
		return
	}
	s.approvalEvent(ctx, run, actor, action)
	if action == "approved" {
		s.nudgeDrainer()
	}
	if action == "expired" || action == "invalidated" {
		writeErr(w, 409, "Approval "+action+". Review a fresh launch.")
		return
	}
	writeJSON(w, 202, map[string]string{"status": action})
}
