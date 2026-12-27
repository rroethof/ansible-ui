package runner

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"io/fs"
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

const cacheBudget = 128 << 20

type depFile struct {
	path string
	data []byte
	mode fs.FileMode
}
type bundle struct {
	files []depFile
	size  int64
	used  time.Time
	hits  int
}
type galaxyCache struct {
	mu      sync.Mutex
	entries map[string]*bundle
	locks   [32]sync.Mutex
}

func (c *galaxyCache) lookup(key string, refresh bool) (*bundle, time.Time, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.entries[key]
	if refresh {
		return nil, time.Time{}, 0
	}
	if b == nil || time.Since(b.used) > 24*time.Hour {
		delete(c.entries, key)
		return nil, time.Time{}, 0
	}
	last := b.used
	b.used = time.Now()
	b.hits++
	return b, last, b.hits
}
func (c *galaxyCache) publish(key string, b *bundle) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]*bundle{}
	}
	now := time.Now()
	for {
		var oldest string
		var total int64
		for k, v := range c.entries {
			if now.Sub(v.used) > 24*time.Hour {
				delete(c.entries, k)
				continue
			}
			total += v.size
			if oldest == "" || v.used.Before(c.entries[oldest].used) {
				oldest = k
			}
		}
		if oldest == "" || (total+b.size <= cacheBudget && len(c.entries) < 64) {
			break
		}
		delete(c.entries, oldest)
	}
	b.used = now
	c.entries[key] = b
}

var exactVersion = regexp.MustCompile(`^v?[0-9]+\.[0-9]+\.[0-9]+$`)
var galaxyName = regexp.MustCompile(`^[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+$`)

type pin struct {
	Name    string
	Version string `yaml:"version,omitempty"`
}
type requirements struct{ Roles, Collections []pin }

func parsePins(raw []byte) (map[string]string, bool) {
	var req requirements
	decode := func(dst any) error {
		d := yaml.NewDecoder(bytes.NewReader(raw))
		d.KnownFields(true)
		if err := d.Decode(dst); err != nil {
			return err
		}
		if d.Decode(new(any)) != io.EOF {
			return fs.ErrInvalid
		}
		return nil
	}
	if decode(&req) != nil {
		req = requirements{}
		if decode(&req.Roles) != nil {
			return nil, false
		}
	}
	pins := map[string]string{}
	for kind, list := range map[string][]pin{"roles": req.Roles, "collections": req.Collections} {
		for _, p := range list {
			if !exactVersion.MatchString(p.Version) || !galaxyName.MatchString(p.Name) {
				return nil, false
			}
			path := "roles/" + p.Name + "/meta/.galaxy_install_info"
			if kind == "collections" {
				path = "collections/ansible_collections/" + strings.ReplaceAll(p.Name, ".", "/") + "/MANIFEST.json"
			}
			if pins[path] != "" {
				return nil, false
			}
			pins[path] = p.Version
		}
	}
	return pins, len(pins) > 0
}

var runtimeID = sync.OnceValue(func() string {
	out, err := exec.Command("ansible-galaxy", "--version").Output()
	if err != nil {
		return ""
	}
	return string(out)
})

func cacheAllowed(spec model.ExecSpec, runtime string) bool {
	if spec.ProjectID == "" || runtime == "" || len(spec.GalaxyArgs) > 0 {
		return false
	}
	for _, item := range os.Environ() {
		if strings.HasPrefix(item, "ANSIBLE_GALAXY_") {
			return false
		}
	}
	for k, v := range spec.Env {
		if strings.HasPrefix(k, "ANSIBLE_GALAXY_") || k == "ANSIBLE_HOME" || k == "HOME" && v != "/tmp" || k == "ANSIBLE_CONFIG" && v != filepath.Join(spec.Dir, "ansible.cfg") {
			return false
		}
	}
	return true
}
func keyBase(spec model.ExecSpec, root *workRoot, runtime string) hash.Hash {
	h := sha256.New()
	enc := json.NewEncoder(h)
	_ = enc.Encode([]string{"https://galaxy.ansible.com", spec.ProjectID, spec.RepoURL, runtime})
	if cfg, err := root.ReadFile("ansible.cfg"); err == nil {
		if bytes.Contains(bytes.ToLower(cfg), []byte("galaxy")) {
			return nil
		}
		_ = enc.Encode(cfg)
	} else if !os.IsNotExist(err) {
		return nil
	}
	return h
}
func dependencyKey(spec model.ExecSpec, files []string, runtime string) (string, map[string]string) {
	if !cacheAllowed(spec, runtime) {
		return "", nil
	}
	root, err := workspace(spec.Dir)
	if err != nil {
		return "", nil
	}
	defer root.Close()
	h := keyBase(spec, root, runtime)
	if h == nil {
		return "", nil
	}
	enc := json.NewEncoder(h)
	pins := map[string]string{}
	for _, name := range files {
		raw, err := root.ReadFile(name)
		if err != nil {
			return "", nil
		}
		group, ok := parsePins(raw)
		if !ok {
			return "", nil
		}
		for k, v := range group {
			if pins[k] != "" {
				return "", nil
			}
			pins[k] = v
		}
		_ = enc.Encode(name)
		_ = enc.Encode(raw)
	}
	_ = enc.Encode(pins)
	return fmt.Sprintf("%x", h.Sum(nil)), pins
}

// Verify installed metadata before publication. Implicit dependencies with
// versions outside the lock set must be resolved again on subsequent runs.
func capture(dir string, pins map[string]string) *bundle {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	b := new(bundle)
	matched := 0
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			link, e := root.Readlink(path)
			if e != nil || filepath.IsAbs(link) || !filepath.IsLocal(filepath.Join(filepath.Dir(path), link)) || len(b.files) >= 25000 {
				return fs.ErrInvalid
			}
			if _, e = root.Stat(path); e != nil {
				return fs.ErrInvalid
			}
			b.files = append(b.files, depFile{path, []byte(link), fs.ModeSymlink})
			b.size += int64(len(path) + len(link) + 96)
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > cacheBudget/2-b.size || len(b.files) >= 25000 {
			return fs.ErrInvalid
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(path, "/meta/.galaxy_install_info") {
			var meta struct{ Version string }
			if yaml.Unmarshal(data, &meta) != nil || pins[path] == "" || meta.Version != pins[path] {
				return fs.ErrInvalid
			}
			matched++
		} else if strings.HasSuffix(path, "/MANIFEST.json") && strings.HasPrefix(path, "collections/ansible_collections/") && strings.Count(path, "/") == 4 {
			var meta struct {
				Info struct{ Version string } `json:"collection_info"`
			}
			if json.Unmarshal(data, &meta) != nil || pins[path] == "" || meta.Info.Version != pins[path] {
				return fs.ErrInvalid
			}
			matched++
		}
		b.files = append(b.files, depFile{path, data, info.Mode().Perm()})
		b.size += int64(len(data) + len(path) + 96)
		return nil
	})
	if err != nil || matched != len(pins) || matched == 0 || b.size > cacheBudget/2 {
		return nil
	}
	return b
}
func (b *bundle) restore(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, f := range b.files {
		if err := root.MkdirAll(filepath.Dir(f.path), 0700); err != nil {
			return err
		}
		if f.mode == fs.ModeSymlink {
			if err := root.Symlink(string(f.data), f.path); err != nil {
				return err
			}
			continue
		}
		if err := root.WriteFile(f.path, f.data, f.mode); err != nil {
			return err
		}
	}
	return nil
}

func (c *galaxyCache) prepare(spec *model.ExecSpec, files []string, dir string, install func(string) error, log func(string, ...any)) error {
	spec.Env["ANSIBLE_ROLES_PATH"] = filepath.Join(dir, "roles") + ":" + filepath.Join(spec.Dir, "roles") + ":/usr/share/ansible/roles:/etc/ansible/roles"
	spec.Env["ANSIBLE_COLLECTIONS_PATH"] = filepath.Join(dir, "collections") + ":" + filepath.Join(spec.Dir, "collections") + ":/usr/share/ansible/collections"
	if spec.GalaxyMode != "" {
		return c.durable(spec, files, dir, install, log)
	}
	key, pins := dependencyKey(*spec, files, runtimeID())
	if key == "" {
		var cleanup func()
		key, pins, files, cleanup = resolvedKey(*spec, files, runtimeID())
		defer cleanup()
		if key != "" {
			log("Galaxy versions verified against current sources")
		}
	}
	if key != "" {
		lock := &c.locks[(int(key[0])*17+int(key[1]))%len(c.locks)]
		lock.Lock()
		defer lock.Unlock()
		if b, last, hits := c.lookup(key, spec.RefreshGalaxy); b != nil {
			if err := b.restore(dir); err != nil {
				return err
			}
			cacheHits.Add(1)
			log("Galaxy cache hit · %d bytes · %d hits · last used %s", b.size, hits, last.UTC().Format(time.RFC3339))
			return nil
		}
		misses.Add(1)
		log("Galaxy cache miss · refresh=%t", spec.RefreshGalaxy)
	} else {
		bypass.Add(1)
		log("Galaxy cache bypass · revalidating dependencies")
	}
	for _, file := range files {
		if err := install(file); err != nil {
			return err
		}
	}
	if key != "" {
		if b := capture(dir, pins); b != nil {
			c.publish(key, b)
			log("Galaxy cache stored · %d bytes", b.size)
		} else {
			log("Galaxy cache skipped · installed versions could not be verified")
		}
	}
	return nil
}
