package api

import (
	"net/http"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

func (s *Server) handleListSchedules(w http.ResponseWriter, r *http.Request) {
	templateID := r.URL.Query().Get("templateId")
	scs, err := s.store.ListSchedules(r.Context(), templateID)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if scope := projectScope(r); scope != "" && templateID == "" {
		out := scs[:0]
		for _, sc := range scs {
			if sc.ProjectID == scope {
				out = append(out, sc)
			}
		}
		scs = out
	}
	writeJSON(w, http.StatusOK, visible(r, scs, func(x *model.Schedule) string { return x.ProjectID }))
}

func (s *Server) handleGetSchedule(w http.ResponseWriter, r *http.Request) {
	sc, err := s.store.GetSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sc)
}

func (s *Server) handleCreateSchedule(w http.ResponseWriter, r *http.Request) {
	var in scheduleInput
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body: "+err.Error())
		return
	}
	sc := &model.Schedule{}
	if !s.applySchedule(w, r, sc, in) {
		return
	}
	if err := s.store.CreateSchedule(r.Context(), sc); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), "", "schedule.created", sc.Name, sc.Cron)
	writeJSON(w, http.StatusCreated, sc)
}

func (s *Server) handleUpdateSchedule(w http.ResponseWriter, r *http.Request) {
	sc, err := s.store.GetSchedule(r.Context(), r.PathValue("id"))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if !s.requireProjectCap(w, r, sc.ProjectID, model.CapEdit) {
		return
	}
	var change struct {
		Name, Cron, RunAt, TemplateID, WorkflowID, Timezone, Overlap *string
		Active, Once                                                 *bool
	}
	if err := decodeJSON(r, &change); err != nil {
		writeErr(w, 400, "invalid schedule")
		return
	}
	in := scheduleInput{Timezone: sc.Timezone, Overlap: sc.Overlap, TemplateID: sc.TemplateID, WorkflowID: sc.WorkflowID, Name: sc.Name, Cron: sc.Cron, Once: sc.Once, Active: &sc.Active, RunAt: change.RunAt}
	if change.TemplateID != nil || change.WorkflowID != nil {
		in.TemplateID, in.WorkflowID = "", ""
		if change.TemplateID != nil {
			in.TemplateID = *change.TemplateID
		}
		if change.WorkflowID != nil {
			in.WorkflowID = *change.WorkflowID
		}
	}
	if change.Name != nil {
		in.Name = *change.Name
	}
	if change.Active != nil {
		in.Active = change.Active
	}
	if change.Once != nil {
		in.Once = *change.Once
	}
	if change.Timezone != nil {
		in.Timezone = *change.Timezone
	}
	if change.Overlap != nil {
		in.Overlap = *change.Overlap
	}
	if change.Cron != nil {
		in.Cron = *change.Cron
	}
	if in.Once && change.Cron != nil || !in.Once && change.RunAt != nil {
		writeErr(w, 400, "incompatible schedule fields")
		return
	}
	if in.Once && sc.Once && change.RunAt == nil && sc.NextRunAt != nil {
		at := sc.NextRunAt.Format(time.RFC3339Nano)
		in.RunAt = &at
	}
	if !s.applySchedule(w, r, sc, in) {
		return
	}
	if err := s.store.UpdateSchedule(r.Context(), sc); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), "", "schedule.updated", sc.Name, sc.Cron)
	writeJSON(w, http.StatusOK, sc)
}

func (s *Server) handleDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	name := id
	if sc, err := s.store.GetSchedule(r.Context(), id); err == nil {
		if !s.requireProjectCap(w, r, sc.ProjectID, model.CapEdit) {
			return
		}
		name = sc.Name
	}
	if err := s.store.DeleteSchedule(r.Context(), id); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), "", "schedule.deleted", name, "")
	w.WriteHeader(http.StatusNoContent)
}

type scheduleInput struct {
	Timezone, Overlap string
	TemplateID        string  `json:"templateId"`
	WorkflowID        string  `json:"workflowId"`
	Name              string  `json:"name"`
	Cron              string  `json:"cron"`
	Once              bool    `json:"once"`
	RunAt             *string `json:"runAt"` // RFC3339, for one-time schedules
	Active            *bool   `json:"active"`
}

func (s *Server) applySchedule(w http.ResponseWriter, r *http.Request, sc *model.Schedule, in scheduleInput) bool {
	if (in.TemplateID == "") == (in.WorkflowID == "") {
		writeErr(w, http.StatusBadRequest, "templateId or workflowId is required")
		return false
	}
	// Resolve the owning project (for RBAC) from the template or workflow.
	var projectID string
	if in.WorkflowID != "" {
		wf, err := s.store.GetWorkflow(r.Context(), in.WorkflowID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "workflow not found")
			return false
		}
		if !s.validateCrossProjectSteps(w, r, wf.ProjectID, wf.Steps) {
			return false
		}
		projectID, sc.TemplateName = wf.ProjectID, wf.Name
	} else {
		tpl, err := s.store.GetTemplate(r.Context(), in.TemplateID)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "template not found")
			return false
		}
		projectID, sc.TemplateName = tpl.ProjectID, tpl.Name
	}
	if !s.requireProjectCap(w, r, projectID, model.CapEdit) {
		return false
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	if sc.ID != "" && sc.ProjectID != projectID {
		writeErr(w, 400, "choose a target in the same project")
		return false
	}
	sc.ProjectID, sc.TemplateID, sc.WorkflowID, sc.Name, sc.Active = projectID, in.TemplateID, in.WorkflowID, in.Name, active
	if in.Overlap == "" {
		in.Overlap = "queue"
	}
	switch in.Overlap {
	case "queue", "skip", "latest":
	default:
		writeErr(w, 400, "Invalid overlap policy")
		return false
	}
	if _, err := scheduleLocation(in.Timezone); err != nil {
		writeErr(w, 400, "Invalid timezone")
		return false
	}
	sc.Timezone, sc.Overlap = in.Timezone, in.Overlap
	sc.Once, sc.Cron = false, ""
	if in.Once {
		if in.RunAt == nil || *in.RunAt == "" {
			writeErr(w, http.StatusBadRequest, "runAt is required for a one-time schedule")
			return false
		}
		at, perr := time.Parse(time.RFC3339, *in.RunAt)
		if perr != nil || !at.After(time.Now()) {
			writeErr(w, http.StatusBadRequest, "choose a future RFC3339 timestamp")
			return false
		}
		sc.Once = true
		sc.NextRunAt = &at
	} else {
		if in.Cron == "" {
			writeErr(w, http.StatusBadRequest, "cron is required (or set once + runAt)")
			return false
		}
		sched, err := zonedCron(in.Cron, in.Timezone)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "invalid cron expression (use 5 fields: min hour dom month dow)")
			return false
		}
		next := sched.Next(time.Now())
		if next.IsZero() {
			writeErr(w, 400, "cron has no next occurrence")
			return false
		}
		sc.Cron = in.Cron
		sc.NextRunAt = &next
	}
	return true
}
