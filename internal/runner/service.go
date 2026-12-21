package runner

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/rroethof/ansible-ui/internal/model"
)

// Only the reviewed port is variable. A user-supplied playbook could override
// Ansible check mode and run arbitrary tasks in the validation phase.
func prepareProbe(spec *model.ExecSpec) error {
	g := spec.Guard
	if g == nil || g.ProbePort == 0 {
		return nil
	}
	if g.ProbePort < 1 || g.ProbePort > 65535 || spec.Playbook != "" || spec.Revision == "" || spec.App != model.AppAnsible || spec.AppBin != "" || len(spec.CliArgs) != 0 || g.Deadline == nil || len(g.Hosts) == 0 {
		return fmt.Errorf("invalid validation scope")
	}
	f, err := os.CreateTemp(spec.Dir, "aui-service-*.yml")
	if err != nil {
		return err
	}
	defer f.Close()
	spec.Playbook = filepath.Base(f.Name())
	_, err = fmt.Fprintf(f, `- name: Check local TCP service
  hosts: all
  gather_facts: false
  tasks:
    - name: Verify TCP listener on 127.0.0.1 port %d
      ansible.builtin.wait_for:
        host: 127.0.0.1
        port: %d
        state: started
        connect_timeout: 2
        timeout: 10
      changed_when: false
`, g.ProbePort, g.ProbePort)
	return err
}
