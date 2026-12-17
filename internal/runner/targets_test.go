package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestListedHosts(t *testing.T) {
	if !slices.Equal(listedHosts("  play #1 (all): all\n    hosts (2):\n      web2\n      web1\n  play #2 (all): all\n    hosts (1):\n      web1"), []string{"web1", "web2"}) {
		t.Fatal("unexpected host set")
	}
	if listedHosts("  play #1 (all): all\n    hosts (0):") == nil {
		t.Fatal("zero matches")
	}
	for _, bad := range []string{"", "    hosts (2):", "  play #1 (all): all\n    hosts (2):\n      one"} {
		if listedHosts(bad) != nil {
			t.Fatal("partial output")
		}
	}
}

func TestTargetSelection(t *testing.T) {
	if _, err := exec.LookPath("ansible-playbook"); err != nil {
		t.Skip("requires ansible-playbook")
	}
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	dir := filepath.Join(data, "projects", "targets")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("inventory.yml", "all:\n  children:\n    web:\n      hosts:\n        one:\n        two:\n    db:\n      hosts:\n        three:\n")
	write("play.yml", "- hosts: web\n  tasks: []\n")
	write("dynamic.sh", "#!/bin/sh\necho '{\"web\":{\"hosts\":[\"one\",\"two\"]},\"_meta\":{\"hostvars\":{}}}'\n")
	for _, source := range []string{"inventory.yml", "dynamic.sh"} {
		s := model.ExecSpec{Dir: dir, Inventory: source, Playbook: "play.yml", Limit: "one", Guard: &model.TargetGuard{Hosts: []string{"one"}, OriginalLimit: "web:!two", Retry: true}}
		if !targetsUnchanged(s) {
			t.Fatal(source)
		}
		s.Guard.OriginalLimit = "two"
		if targetsUnchanged(s) {
			t.Fatal("original limit escaped")
		}
		s.Limit = "all"
		if targetsUnchanged(s) {
			t.Fatal("host expansion")
		}
	}
}
