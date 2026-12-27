package runner

import (
	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/version"
	"os"
	"os/exec"
	"regexp"
	"sync/atomic"
	"syscall"
)

var prepared, prepMS, cacheHits, misses, bypass atomic.Int64
var coreVersion = regexp.MustCompile(`\[core ([0-9a-zA-Z.+_-]+)\]`)

func Health() model.RunnerHealth {
	h := model.RunnerHealth{Version: version.Release, Free: -1, Prepared: prepared.Load(), PrepMS: prepMS.Load(), Hits: cacheHits.Load(), Misses: misses.Load(), Bypass: bypass.Load()}
	h.GalaxyPolicy = cacheDir() != ""
	h.OfflineUses = offlineUses.Load()
	h.GalaxyFailures = galaxyFailures.Load()
	h.GalaxyRetries = galaxyRetries.Load()
	if dir := cacheDir(); dir != "" {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.Mode().IsRegular() {
				h.CacheBytes += info.Size()
			}
		}
	}
	if m := coreVersion.FindStringSubmatch(runtimeID()); len(m) == 2 {
		h.Ansible = m[1]
	}
	for _, cmd := range []string{"ansible-playbook", "ansible-galaxy", "git", "ssh", "terraform", "tofu", "kubectl", "pulumi", "pwsh", "bash", "python3"} {
		if _, err := exec.LookPath(cmd); err == nil {
			h.Capabilities = append(h.Capabilities, cmd)
		}
	}
	var fs syscall.Statfs_t
	if syscall.Statfs(os.TempDir(), &fs) == nil {
		h.Free = int64(fs.Bavail) * int64(fs.Bsize)
	}
	return h
}
