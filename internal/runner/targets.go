package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

var hostCount = regexp.MustCompile(`^    hosts \(([0-9]+)\):$`)

// Never treat a partial listing or different callback format as zero matches.
func listedHosts(out string) []string {
	seen := map[string]bool{}
	lines := strings.Split(out, "\n")
	plays, lists := 0, 0
	for i, line := range lines {
		if strings.HasPrefix(line, "  play #") {
			plays++
		}
		m := hostCount.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		lists++
		n, err := strconv.Atoi(m[1])
		if err != nil || n > len(lines)-i-1 {
			return nil
		}
		for _, row := range lines[i+1 : i+1+n] {
			h := strings.TrimSpace(row)
			if !strings.HasPrefix(row, "      ") || h == "" || strings.ContainsAny(h, " \t") {
				return nil
			}
			seen[h] = true
		}
	}
	if lists == 0 || plays != lists {
		return nil
	}
	hosts := make([]string, 0, len(seen))
	for h := range seen {
		hosts = append(hosts, h)
	}
	slices.Sort(hosts)
	return hosts
}

func listTargets(root *workRoot, inv, play, limit string) model.InventoryListResult {
	unknown := model.InventoryListResult{Error: "Target preview unavailable"}
	if !filepath.IsLocal(play) || strings.HasPrefix(play, "-") || strings.Contains(limit, "@") {
		return unknown
	}
	if info, err := root.Stat(play); err != nil || !info.Mode().IsRegular() {
		return unknown
	}
	args := []string{"--list-hosts", "-i", inv}
	if limit != "" {
		args = append(args, "--limit="+limit)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ansible-playbook", append(args, "--", play)...)
	cmd.Dir = root.dir
	cmd.Env = append(os.Environ(), "HOME=/tmp", "ANSIBLE_FORCE_COLOR=False", "ANSIBLE_NOCOLOR=True", "ANSIBLE_INVENTORY_UNPARSED_FAILED=True", "ANSIBLE_INVENTORY_ANY_UNPARSED_IS_FAILED=True")
	if _, err := root.Stat("ansible.cfg"); err == nil {
		cmd.Env = append(cmd.Env, "ANSIBLE_CONFIG="+filepath.Join(root.dir, "ansible.cfg"))
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "leaves us with no hosts to target") {
			return model.InventoryListResult{Targets: []string{}}
		}
		return unknown
	}
	hosts := listedHosts(string(out))
	if hosts == nil {
		return unknown
	}
	return model.InventoryListResult{Targets: hosts}
}

// Repeat resolution on the assigned runner after queueing and approval.
func targetsUnchanged(spec model.ExecSpec) bool {
	g := spec.Guard
	if g == nil {
		return true
	}
	if len(g.Hosts) == 0 || len(spec.CliArgs) > 0 {
		return false
	}
	query := model.InventoryListSpec{Dir: spec.Dir, InventoryArg: spec.Inventory, Playbook: spec.Playbook, Limit: spec.Limit}
	actual := ListInventory(query).Targets
	if !slices.Equal(actual, g.Hosts) {
		return false
	}
	if g.Retry {
		query.Limit = g.OriginalLimit
		allowed := ListInventory(query).Targets
		for _, h := range actual {
			if _, ok := slices.BinarySearch(allowed, h); !ok {
				return false
			}
		}
	}
	return g.Deadline == nil || time.Now().Before(*g.Deadline)
}
