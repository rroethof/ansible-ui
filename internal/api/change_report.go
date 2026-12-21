package api

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"
	"slices"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

//go:embed change_report.html
var reportHTML string
var printable = template.Must(template.New("report").Parse(reportHTML))

// Export types intentionally contain no raw run, workflow or launch records.
type outcomes struct {
	Completed   []string `json:"completed"`
	Failed      []string `json:"failed"`
	Skipped     []string `json:"skipped"`
	Outstanding []string `json:"outstanding"`
}
type reportPhase struct {
	Batch    int        `json:"batch"`
	Phase    string     `json:"phase"`
	Status   string     `json:"status"`
	Port     int        `json:"port,omitempty"`
	Hosts    []string   `json:"hosts"`
	RunID    string     `json:"runId,omitempty"`
	URL      string     `json:"url,omitempty"`
	Approver string     `json:"approver,omitempty"`
	Finished *time.Time `json:"finishedAt,omitempty"`
	Gap      string     `json:"gap,omitempty"`
	outcomes
}
type maintenanceReport struct {
	Version   int           `json:"schemaVersion"`
	Plan      string        `json:"planId"`
	Project   string        `json:"projectId"`
	Template  string        `json:"templateId"`
	Inventory string        `json:"inventoryId"`
	Status    string        `json:"status"`
	Requester string        `json:"requester"`
	Reference string        `json:"reference"`
	Revision  string        `json:"revision"`
	Created   time.Time     `json:"createdAt"`
	Deadline  time.Time     `json:"deadline"`
	Generated time.Time     `json:"generatedAt"`
	Scope     []string      `json:"reviewedHosts"`
	Summary   outcomes      `json:"summary"`
	Phases    []reportPhase `json:"phases"`
}

func emptyOutcomes() outcomes { return outcomes{[]string{}, []string{}, []string{}, []string{}} }
func (o *outcomes) add(b *model.Batch) {
	for _, h := range b.Hosts {
		switch {
		case slices.Contains(b.Failed, h):
			o.Failed = append(o.Failed, h)
		case slices.Contains(b.Skipped, h):
			o.Skipped = append(o.Skipped, h)
		case slices.Contains(b.Completed, h):
			o.Completed = append(o.Completed, h)
		default:
			o.Outstanding = append(o.Outstanding, h)
		}
	}
}

func buildReport(wr *model.WorkflowRun, runs map[string]store.ReportRun) *maintenanceReport {
	if len(wr.Steps) == 0 || wr.Steps[0].Batch == nil {
		return nil
	}
	first := wr.Steps[0]
	m := &maintenanceReport{Version: 1, Plan: wr.ID, Project: wr.ProjectID, Template: first.TemplateID, Inventory: first.InventoryID, Status: wr.Status, Requester: wr.TriggeredBy, Reference: first.Batch.Reference, Revision: first.Batch.Revision, Created: wr.CreatedAt.UTC(), Deadline: first.Batch.Deadline.UTC(), Generated: time.Now().UTC(), Summary: emptyOutcomes()}
	batch := 0
	for i, st := range wr.Steps {
		b := st.Batch
		if b == nil {
			return nil
		}
		if b.Phase == "" || b.Phase == "Pre-check" || b.Phase == "Change" && b.Port == 0 {
			batch++
		}
		phase := b.Phase
		if phase == "" {
			phase = "Change"
		}
		p := reportPhase{Batch: batch, Phase: phase, Status: st.Status, Hosts: b.Hosts, RunID: st.RunID, outcomes: emptyOutcomes()}
		p.add(b)
		if phase == "Change" {
			m.Scope = append(m.Scope, b.Hosts...)
			m.Summary.add(b)
		} else {
			p.Port = b.Port
		}
		if st.RunID != "" {
			if run, ok := runs[st.RunID]; ok && run.Step == i {
				p.URL = "/runs/" + st.RunID
				p.Approver = run.Approver
				p.Finished = run.Finished
				if m.Reference == "" {
					m.Reference = run.Reference
				}
				if m.Revision == "" {
					m.Revision = run.Revision
				}
				if run.Finished != nil && !run.HasOutput {
					p.Gap = "Run output unavailable"
				}
			} else {
				p.Gap = "Run no longer available. Only the saved batch outcome remains."
			}
		}
		m.Phases = append(m.Phases, p)
	}
	return m
}

func (s *Server) changeReport(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if !browserUser(r) {
		writeErr(w, 403, "Sign in to export a change report")
		return
	}
	format := r.URL.Query().Get("format")
	if format != "print" && format != "json" {
		writeErr(w, 400, "Choose print or json")
		return
	}
	ctx := r.Context()
	wr, err := s.store.GetWorkflowRun(ctx, r.PathValue("id"))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	u := currentUser(r)
	if !allowed(ctx, wr.ProjectID, model.CapView) {
		writeErr(w, 403, "Project unavailable")
		return
	}
	runs, err := s.store.ReportRuns(ctx, wr.ProjectID, wr.ID)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	report := buildReport(wr, runs)
	if report == nil {
		writeErr(w, 404, "Only staged plans have change reports")
		return
	}
	var buf bytes.Buffer
	if format == "print" {
		err = printable.Execute(&buf, report)
	} else {
		err = json.NewEncoder(&buf).Encode(report)
	}
	if err != nil {
		writeErr(w, 500, "Report unavailable")
		return
	}
	if !s.store.CanLaunchAs(ctx, u.ID, wr.ProjectID, model.CapView) {
		writeErr(w, 403, "Project unavailable")
		return
	}
	event := &model.Activity{Actor: u.Username, Action: "change.export", Target: wr.ID, Project: wr.ProjectID, Detail: format, Correlation: wr.ID}
	if err = s.store.AddActivity(ctx, event); err != nil {
		writeErr(w, 503, "Export audit unavailable")
		return
	}
	s.emitAudit(event)
	if format == "print" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	} else {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="change-`+wr.ID+`.json"`)
	}
	_, _ = w.Write(buf.Bytes())
}
