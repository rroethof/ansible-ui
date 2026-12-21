package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestPrepareProbe(t *testing.T) {
	end := time.Now().Add(time.Hour)
	spec := model.ExecSpec{App: model.AppAnsible, Dir: t.TempDir(), Guard: &model.TargetGuard{Deadline: &end, Hosts: []string{"pilot"}, ProbePort: 443}}
	if prepareProbe(&spec) == nil {
		t.Fatal("unversioned probe")
	}
	spec.Revision = "revision"
	spec.Playbook = "change.yml"
	if prepareProbe(&spec) == nil {
		t.Fatal("change playbook in probe")
	}
	spec.Playbook = ""
	if err := prepareProbe(&spec); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(spec.Dir, spec.Playbook))
	if err != nil || !strings.Contains(string(raw), "port: 443") || !strings.Contains(string(raw), "ansible.builtin.wait_for:") {
		t.Fatal("wrong probe", err)
	}
}
