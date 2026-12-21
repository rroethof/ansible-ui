package api

import (
	"github.com/rroethof/ansible-ui/internal/model"
	"testing"
)

func TestBatchPartition(t *testing.T) {
	hosts := []string{"a", "b", "c"}
	if !validPartition(hosts, [][]string{{"c", "a"}, {"b"}}) {
		t.Fatal("valid selection rejected")
	}
	for _, parts := range [][][]string{{{"a", "b", "c"}}, {{"a", "b"}, {}}, {{"a"}, {"b", "b"}}, {{"a"}, {"b", "*"}}, {{"a", "c"}, {"b", "c"}}} {
		if validPartition(hosts, parts) {
			t.Fatalf("invalid partition %v", parts)
		}
	}
}

func TestBatchGate(t *testing.T) {
	header := "PLAY RECAP ***************************\n"
	good := "a : ok=1 changed=0 unreachable=0 failed=0 skipped=0 rescued=0 ignored=0\n"
	b := func() *model.Batch { return &model.Batch{Hosts: []string{"a"}} }
	if !batchResult(b(), []byte(header+good), "success") {
		t.Fatal("clean pilot blocked")
	}
	for _, row := range []string{"", good + good, good + header, "a : ok=0 changed=0 unreachable=0 failed=0 skipped=1 rescued=0 ignored=0\n", "a : ok=1 changed=0 unreachable=1 failed=0 skipped=0 rescued=0 ignored=0\n", "a : ok=1 changed=0 unreachable=0 failed=1 skipped=0 rescued=0 ignored=0\n"} {
		if batchResult(b(), []byte(header+row), "success") {
			t.Fatalf("unsafe gate opened for %q", row)
		}
	}
}

func TestServiceGate(t *testing.T) {
	b := &model.Batch{Hosts: []string{"a"}, Port: 443, Phase: "Pre-check"}
	wr := &model.WorkflowRun{Steps: []model.WorkflowRunStep{{Batch: b}}}
	digest := planDigest(wr, "rev", "stamp")
	for _, change := range []model.Batch{
		{Hosts: b.Hosts, Port: 80, Phase: b.Phase},
		{Hosts: b.Hosts, Port: b.Port, Phase: "Change"},
		{Hosts: b.Hosts, Port: b.Port, Phase: b.Phase, RecoveryID: "another"},
	} {
		wr.Steps[0].Batch = &change
		if planDigest(wr, "rev", "stamp") == digest {
			t.Fatal("approval reused after service plan change")
		}
	}
	out := []byte("PLAY RECAP ***************************\na : ok=1 changed=1 unreachable=0 failed=0 skipped=0 rescued=0 ignored=0\n")
	if batchResult(b, out, "success") {
		t.Fatal("validation reported a change")
	}
}
