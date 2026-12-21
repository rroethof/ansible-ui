package api

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

func TestReportProjection(t *testing.T) {
	wr := &model.WorkflowRun{ID: "wfr_test", Name: "private-title", Variables: map[string]any{"password": "private-value"}, TriggeredBy: "alex"}
	if buildReport(wr, nil) != nil {
		t.Fatal("ordinary workflow exported")
	}
	for _, phase := range []string{"Pre-check", "Change", "Post-check"} {
		b := &model.Batch{Port: 443, Phase: phase, Hosts: []string{"a", "b"}, Completed: []string{"a", "b"}, RecoveryID: "private-id", Fingerprint: "private-hash"}
		if phase == "Change" {
			b.Completed = []string{"a"}
			b.Skipped = []string{"b"}
		}
		if phase == "Post-check" {
			b.Completed = nil
		}
		wr.Steps = append(wr.Steps, model.WorkflowRunStep{Batch: b, Status: "success"})
	}
	wr.Steps[0].Batch.Reference = "<script>alert(1)</script>"
	wr.Steps[1].RunID = "run_test"
	report := buildReport(wr, map[string]store.ReportRun{"run_test": {Step: 1, Approver: "reviewer", Revision: "abc"}})
	if len(report.Scope) != 2 || len(report.Summary.Completed) != 1 || len(report.Summary.Skipped) != 1 || report.Phases[2].Batch != 1 || len(report.Phases[2].Outstanding) != 2 {
		t.Fatal(report)
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	var page bytes.Buffer
	if err := printable.Execute(&page, report); err != nil {
		t.Fatal(err)
	}
	for _, output := range []string{string(data), page.String()} {
		if strings.Contains(output, "private-") || strings.Contains(output, "<script>") || !strings.Contains(output, "reviewer") || !strings.Contains(output, "/runs/run_test") {
			t.Fatal("unsafe or incomplete export")
		}
	}
}
