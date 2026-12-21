package runner

import (
	"crypto/rand"
	"fmt"
	"os"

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
	root, err := workspace(spec.Dir)
	if err != nil {
		return err
	}
	defer root.Close()
	name := "aui-service-" + rand.Text() + ".yml"
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}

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
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = root.Remove(name)
		return err
	}
	spec.Playbook = name
	return nil
}
