package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"gopkg.in/yaml.v3"
)

type gitRole struct {
	Name    string
	Version string `yaml:"version,omitempty"`
	Src     string `yaml:"src,omitempty"`
	SCM     string `yaml:"scm,omitempty"`
}
type lockInput struct {
	Roles       []gitRole `yaml:"roles,omitempty"`
	Collections []pin     `yaml:"collections,omitempty"`
}

var roleName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
var sshSource = regexp.MustCompile(`^(ssh://git@[A-Za-z0-9.-]+(:[0-9]+)?/|git@[A-Za-z0-9.-]+:)[a-zA-Z0-9_./-]+$`)
var roleBranchName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./-]*$`)

func latest(ctx context.Context, name string) string {
	endpoint := "https://galaxy.ansible.com/api/v3/plugin/ansible/content/published/collections/index/" + strings.Replace(name, ".", "/", 1) + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var reply struct {
		Highest pin `json:"highest_version"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&reply) != nil {
		return ""
	}
	return reply.Highest.Version
}
func resolveBranch(ctx context.Context, spec model.ExecSpec, role gitRole) string {
	ref := "refs/heads/" + role.Version
	cmd := exec.CommandContext(ctx, "git", "-c", "protocol.allow=never", "-c", "protocol.ssh.allow=always", "ls-remote", "--exit-code", "--refs", "--", role.Src, ref)
	cmd.Dir = spec.Dir
	cmd.Env = append(buildEnv(spec), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	fields := strings.Fields(string(out))
	if err != nil || len(fields) != 2 || fields[1] != ref {
		return ""
	}
	return fields[0]
}

// Resolve moving refs before lookup, then install from the same immutable
// versions. Ambiguous sources and incomplete lookups use normal Galaxy resolution.
func resolveLock(spec model.ExecSpec, raw []byte) ([]byte, map[string]string) {
	var req lockInput
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || len(req.Roles)+len(req.Collections) > 64 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	defer wg.Wait()
	slots := make(chan struct{}, 4)
	schedule := func(f func()) { slots <- struct{}{}; wg.Go(func() { defer func() { <-slots }(); f() }) }
	pins := map[string]string{}
	for i := range req.Roles {
		r := &req.Roles[i]
		if !roleName.MatchString(r.Name) {
			return nil, nil
		}
		if r.Src == "" {
			if r.SCM != "" || !exactVersion.MatchString(r.Version) {
				return nil, nil
			}
			continue
		}
		if r.SCM != "git" || !sshSource.MatchString(r.Src) || !roleBranchName.MatchString(r.Version) {
			return nil, nil
		}
		if objectID.MatchString(r.Version) {
			continue
		}
		schedule(func() { r.Version = resolveBranch(ctx, spec, *r) })
	}
	for i := range req.Collections {
		p := &req.Collections[i]
		if !galaxyName.MatchString(p.Name) {
			return nil, nil
		}
		if p.Version == "" {
			schedule(func() { p.Version = latest(ctx, p.Name) })
		}
	}
	wg.Wait()
	for _, r := range req.Roles {
		if r.Src != "" && !objectID.MatchString(r.Version) {
			return nil, nil
		}
		pins["roles/"+r.Name+"/meta/.galaxy_install_info"] = r.Version
	}
	for _, p := range req.Collections {
		if !exactVersion.MatchString(p.Version) {
			return nil, nil
		}
		pins["collections/ansible_collections/"+strings.Replace(p.Name, ".", "/", 1)+"/MANIFEST.json"] = p.Version
	}
	if len(pins) == 0 || len(pins) != len(req.Roles)+len(req.Collections) {
		return nil, nil
	}
	locked, err := yaml.Marshal(req)
	if err != nil {
		return nil, nil
	}
	return locked, pins
}

func resolvedKey(spec model.ExecSpec, files []string, runtime string) (string, map[string]string, []string, func()) {
	none := func() {}
	if len(files) != 1 || !cacheAllowed(spec, runtime) {
		return "", nil, files, none
	}
	root, err := workspace(spec.Dir)
	if err != nil {
		return "", nil, files, none
	}
	defer root.Close()
	raw, err := root.ReadFile(files[0])
	if err != nil {
		return "", nil, files, none
	}
	h := keyBase(spec, root, runtime)
	if h == nil {
		return "", nil, files, none
	}
	locked, pins := resolveLock(spec, raw)
	if locked == nil {
		return "", nil, files, none
	}
	dir, err := os.MkdirTemp("", "aui-lock-")
	if err != nil {
		return "", nil, files, none
	}
	cleanup := func() { os.RemoveAll(dir) }
	path := filepath.Join(dir, "requirements.yml")
	if os.WriteFile(path, locked, 0600) != nil {
		cleanup()
		return "", nil, files, none
	}
	_ = json.NewEncoder(h).Encode([]string{files[0], string(raw), string(locked)})
	return fmt.Sprintf("%x", h.Sum(nil)), pins, []string{path}, cleanup
}
