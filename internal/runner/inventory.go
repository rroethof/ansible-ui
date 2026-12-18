package runner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

// ListInventory resolves an inventory's hosts/groups by running
// `ansible-inventory --list` in the project working dir — exactly how a run
// would resolve it, so static, file and dynamic/plugin inventories all work.
// Inline content (static inventories) is materialised to a transient file first.
func ListInventory(spec model.InventoryListSpec) model.InventoryListResult {
	root, err := workspace(spec.Dir)
	if err != nil {
		return model.InventoryListResult{Error: err.Error()}
	}
	defer root.Close()
	dir := root.dir
	invArg := spec.InventoryArg
	if spec.InlineContent != "" {
		invArg, err = inlineInventory(root.Root, spec.InlineContent)
		if err != nil {
			return model.InventoryListResult{Error: err.Error()}
		}
		defer root.Remove(invArg)
	} else if invArg != "" {
		if !filepath.IsLocal(invArg) {
			return model.InventoryListResult{Error: "invalid inventory path"}
		}
		if _, err = root.Stat(invArg); err != nil {
			return model.InventoryListResult{Error: "inventory unavailable"}
		}
	}
	if invArg == "" {
		return model.InventoryListResult{Error: "no inventory to resolve"}
	}

	if spec.Playbook != "" {
		return listTargets(root, invArg, spec.Playbook, spec.Limit)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ansible-inventory", "-i", invArg, "--list")
	cmd.Dir = dir
	env := append(os.Environ(), "HOME=/tmp", "ANSIBLE_LOCALHOST_WARNING=False",
		"ANSIBLE_INVENTORY_UNPARSED_WARNING=False")
	if _, err := root.Stat("ansible.cfg"); err == nil {
		env = append(env, "ANSIBLE_CONFIG="+filepath.Join(dir, "ansible.cfg"))
	}
	for k, v := range spec.Env {
		env = append(env, k+"="+v)
	}
	// Only names and group membership are needed for previews and monitor
	// discovery. Loading group_vars/host_vars here would require run-time
	// Vault credentials even when the inventory itself is readable.
	env = append(env, "ANSIBLE_VARS_ENABLED=", "ANSIBLE_RUN_VARS_PLUGINS=demand", "ANSIBLE_INVENTORY_UNPARSED_FAILED=True")
	cmd.Env = withHostKeyChecking(env)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return model.InventoryListResult{Error: msg}
	}
	return model.InventoryListResult{JSON: stdout.String(), Incomplete: strings.TrimSpace(stderr.String()) != ""}
}
