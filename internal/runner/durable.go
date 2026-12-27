package runner

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"gopkg.in/yaml.v3"
)

var offlineUses, galaxyFailures, galaxyRetries atomic.Int64
var errBundle = errors.New("Galaxy bundle incomplete, incompatible or untrusted")

type dependencyPlan struct {
	key    string
	source string
	inputs []lockInput
}

func planDependencies(s model.ExecSpec, files []string) (dependencyPlan, error) {
	var p dependencyPlan
	if s.ProjectID == "" || len(s.GalaxyKey) != 32 || len(s.GalaxyArgs) != 0 || runtimeID() == "" {
		return p, errors.New("managed Galaxy requires project, runtime and default installation flags")
	}
	root, err := workspace(s.Dir)
	if err != nil {
		return p, err
	}
	defer root.Close()
	p.source = "https://galaxy.ansible.com"
	if v := s.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_URL"]; v != "" {
		u, e := url.Parse(v)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || s.Env["ANSIBLE_GALAXY_SERVER_LIST"] != "ansible_ui" {
			return p, errors.New("invalid Galaxy source")
		}
		p.source = v
	}
	for _, v := range os.Environ() {
		if strings.HasPrefix(v, "ANSIBLE_GALAXY_") {
			return p, errors.New("configure managed Galaxy sources in administration")
		}
	}
	for k, v := range s.Env {
		if k == "ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_USERNAME" || k == "ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_PASSWORD" || k == "ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_URL" || k == "ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_TOKEN" || k == "ANSIBLE_GALAXY_SERVER_LIST" {
			continue
		}
		if strings.HasPrefix(k, "ANSIBLE_GALAXY_") || k == "ANSIBLE_HOME" || k == "ANSIBLE_CONFIG" && v != filepath.Join(s.Dir, "ansible.cfg") {
			return p, errors.New("unsupported managed Galaxy environment")
		}
	}
	cfg, e := root.ReadFile("ansible.cfg")
	if e != nil && !os.IsNotExist(e) {
		return p, e
	}
	if bytes.Contains(bytes.ToLower(cfg), []byte("galaxy")) {
		return p, errors.New("managed Galaxy cannot override repository Galaxy settings")
	}
	h := hmac.New(sha256.New, s.GalaxyKey)
	enc := json.NewEncoder(h)
	_ = enc.Encode([]string{"v1", s.ProjectID, s.RepoURL, p.source, runtimeID(), string(cfg), s.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_TOKEN"]})
	if username := s.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_USERNAME"]; username != "" {
		_ = enc.Encode([]string{username, s.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_PASSWORD"]})
	}
	for _, name := range files {
		raw, e := root.ReadFile(name)
		if e != nil {
			return p, e
		}
		_ = enc.Encode([]string{name, string(raw)})
		var req lockInput
		decode := func(v any) bool {
			d := yaml.NewDecoder(bytes.NewReader(raw))
			d.KnownFields(true)
			return d.Decode(v) == nil && d.Decode(new(any)) == io.EOF
		}
		if !decode(&req) {
			req = lockInput{}
			if !decode(&req.Roles) {
				return p, errBundle
			}
		}
		for _, r := range req.Roles {
			if !roleName.MatchString(r.Name) || r.Name == ".." || r.Src != "" && (r.SCM != "git" || !sshSource.MatchString(r.Src) || !roleBranchName.MatchString(r.Version)) || r.Src == "" && (r.SCM != "" || !galaxyName.MatchString(r.Name)) {
				return p, errBundle
			}
		}
		for _, c := range req.Collections {
			if !galaxyName.MatchString(c.Name) {
				return p, errBundle
			}
		}
		p.inputs = append(p.inputs, req)
	}
	p.key = fmt.Sprintf("%x", h.Sum(nil))
	return p, nil
}

type storedFile struct {
	Path string
	Data []byte
	Mode fs.FileMode
}
type generation struct {
	Created  int64
	Versions map[string]string
	Files    []storedFile
}

func cacheDir() string { return os.Getenv("GALAXY_CACHE_DIR") }
func bundleCipher(key []byte) (cipher.AEAD, error) {
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func loadGeneration(key []byte, id string) (*generation, error) {
	return readGeneration(key, id, "")
}
func readGeneration(key []byte, id, suffix string) (*generation, error) {
	root, err := os.OpenRoot(cacheDir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	filename := id + ".bundle" + suffix
	st, err := root.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errBundle
	}
	f, err := root.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > cacheBudget {
		return nil, errBundle
	}
	raw, err := io.ReadAll(io.LimitReader(f, cacheBudget+1))
	if err != nil || len(raw) <= sha256.Size || len(raw) > cacheBudget {
		return nil, errBundle
	}
	aead, err := bundleCipher(key)
	if err != nil {
		return nil, errBundle
	}
	raw, err = aead.Open(raw[:0], nil, raw, []byte(id))
	if err != nil {
		return nil, errBundle
	}
	var g generation
	if json.Unmarshal(raw, &g) != nil || len(g.Versions) == 0 || len(g.Files) == 0 {
		return nil, errBundle
	}
	return &g, nil
}
func saveGeneration(key []byte, id string, b *bundle, pins map[string]string) error {
	g := generation{Created: time.Now().Unix(), Versions: pins}
	for _, f := range b.files {
		g.Files = append(g.Files, storedFile{f.path, f.data, f.mode})
	}
	raw, err := json.Marshal(g)
	if err != nil || len(raw)+sha256.Size > cacheBudget {
		return errBundle
	}
	dir := cacheDir()
	if !filepath.IsAbs(dir) {
		return errors.New("GALAXY_CACHE_DIR must be an absolute runner volume")
	}
	f, err := os.CreateTemp(dir, ".staging-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	aead, err := bundleCipher(key)
	if err != nil {
		return err
	}
	raw = aead.Seal(nil, nil, raw, []byte(id))
	if _, err = f.Write(raw); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	dst := filepath.Join(dir, id+".bundle")
	if _, e := loadGeneration(key, id); e == nil {
		prev := dst + ".previous"
		if err = os.Remove(prev); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err = os.Link(dst, prev); err != nil {
			return err
		}
	}
	return os.Rename(f.Name(), dst)
}
func (g *generation) restore(dir string) error {
	b := new(bundle)
	for _, f := range g.Files {
		b.files = append(b.files, depFile{f.Path, f.Data, f.Mode})
	}
	return b.restore(dir)
}

func (p dependencyPlan) installFiles(s model.ExecSpec, install func(string) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir, e := os.MkdirTemp("", "aui-resolve-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	for i, req := range p.inputs {
		for j, r := range req.Roles {
			if r.Src != "" && !objectID.MatchString(r.Version) {
				v := resolveBranch(ctx, s, r)
				if v == "" {
					return errors.New("could not resolve Git role revision")
				}
				req.Roles[j].Version = v
			}
		}
		raw, e := yaml.Marshal(req)
		if e != nil {
			return e
		}
		name := filepath.Join(dir, fmt.Sprintf("requirements-%d.yml", i))
		if e = os.WriteFile(name, raw, 0600); e != nil {
			return e
		}
		if e = install(name); e != nil {
			return e
		}
	}
	return nil
}

// Validate every direct and transitive requirement using the installed
// Ansible version's own constraint semantics. No Galaxy client is constructed.
func verifiedPins(dir string, inputs []lockInput) (map[string]string, error) {
	raw, _ := json.Marshal(inputs)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", verifyMetadata, dir)
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	var pins map[string]string
	if err != nil || json.Unmarshal(out, &pins) != nil || len(pins) == 0 {
		return nil, errBundle
	}
	return pins, nil
}

func (c *galaxyCache) durable(s *model.ExecSpec, files []string, dir string, install func(string) error, log func(string, ...any)) error {
	if s.GalaxyMode != "online" && s.GalaxyMode != "prefer-cache" && s.GalaxyMode != "offline" {
		return errBundle
	}
	if !filepath.IsAbs(cacheDir()) {
		return errors.New("managed Galaxy requires a dedicated GALAXY_CACHE_DIR volume")
	}
	p, e := planDependencies(*s, files)
	if e != nil {
		return e
	}
	log("Galaxy mode %s · set %s", s.GalaxyMode, p.key)
	lock := &c.locks[(int(p.key[0])*17+int(p.key[1]))%len(c.locks)]
	lock.Lock()
	defer lock.Unlock()
	if s.GalaxyMode == "offline" && s.RefreshGalaxy {
		return errors.New("offline refresh forbidden")
	}
	dst := filepath.Join(cacheDir(), p.key+".bundle")
	_, pinErr := os.Lstat(dst + ".pin")
	pinned := !os.IsNotExist(pinErr)
	switch s.GalaxyTask {
	case "rollback", "import":
		if pinned {
			return errors.New("unpin before replacing this generation")
		}
		suffix := ".previous"
		if s.GalaxyTask == "import" {
			suffix = ".import"
		}
		g, err := readGeneration(s.GalaxyKey, p.key, suffix)
		if err != nil {
			return errBundle
		}
		if err = g.restore(dir); err != nil {
			return err
		}
		b := capture(dir, g.Versions)
		if b == nil {
			return errBundle
		}
		return saveGeneration(s.GalaxyKey, p.key, b, g.Versions)
	case "unpin":
		return os.Remove(dst + ".pin")
	}
	if pinned && s.RefreshGalaxy {
		return errors.New("unpin before refreshing this generation")
	}
	if pinned || s.GalaxyMode != "online" && !s.RefreshGalaxy {
		g, err := loadGeneration(s.GalaxyKey, p.key)
		if err == nil {
			if e = g.restore(dir); e != nil {
				return e
			}
			if s.GalaxyTask == "pin" {
				f, err := os.OpenFile(dst+".pin", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if err != nil {
					return err
				}
				return f.Close()
			}
			if s.GalaxyTask == "preview" {
				log("Current generation protected · pinned=%t", pinned)
				if prev, e := os.Lstat(dst + ".previous"); e == nil {
					log("Previous generation retained for rollback · %d bytes", prev.Size())
				}
			}
			cacheHits.Add(1)
			offlineUses.Add(1)
			logVersions(g.Versions, log)
			log("Galaxy cache hit · %d dependencies · validated %s · no upstream requests", len(g.Versions), time.Unix(g.Created, 0).UTC().Format(time.RFC3339))
			return nil
		}
		if pinned || !os.IsNotExist(err) {
			return errBundle
		}
		if s.GalaxyMode == "offline" {
			misses.Add(1)
			return errors.New("offline Galaxy cache miss; pre-warm this runner first")
		}
	}
	misses.Add(1)
	log("Galaxy cache miss or explicit refresh")
	if e = p.installFiles(*s, install); e != nil {
		galaxyFailures.Add(1)
		return e
	}
	pins, e := verifiedPins(dir, p.inputs)
	if e != nil {
		return e
	}
	b := capture(dir, pins)
	if b == nil {
		return errBundle
	}
	if e = saveGeneration(s.GalaxyKey, p.key, b, pins); e != nil {
		return e
	}
	logVersions(pins, log)
	log("Galaxy cache stored · %d dependencies · %d bytes", len(pins), b.size)
	return nil
}

func logVersions(pins map[string]string, log func(string, ...any)) {
	var names []string
	for k := range pins {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		name := strings.TrimSuffix(strings.TrimSuffix(k, "/MANIFEST.json"), "/meta/.galaxy_install_info")
		log("Galaxy dependency %q · %q", name, pins[k])
	}
}
