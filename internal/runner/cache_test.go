package runner

import (
	"github.com/rroethof/ansible-ui/internal/model"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func fixture(t *testing.T, dir, path, content string) {
	t.Helper()
	full := filepath.Join(dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestPinnedRevisions(t *testing.T) {
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	repo := filepath.Join(data, "repos", "example")
	git := func(args ...string) string {
		c := exec.Command("git", args...)
		c.Dir = repo
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	var queue []model.ExecSpec
	for _, text := range []string{"first", "second"} {
		fixture(t, repo, "sub/play.yml", text)
		git("init", "-q")
		git("add", ".")
		git("-c", "user.name=CI", "-c", "user.email=test@example.org", "commit", "--no-gpg-sign", "-qm", text)
		queue = append(queue, model.ExecSpec{Dir: filepath.Join(repo, "sub"), Revision: git("rev-parse", "HEAD"), Inventory: ".aui-inv-run", InlineInventory: []byte(text)})
	}
	for i, spec := range queue {
		cleanup, err := isolate(&spec, t.Logf)
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		for _, file := range []string{"play.yml", spec.Inventory} {
			got, err := os.ReadFile(filepath.Join(spec.Dir, file))
			if err != nil || string(got) != string(queue[i].InlineInventory) {
				t.Fatal(file, err)
			}
		}
	}
	queue[0].Revision = strings.Repeat("a", 40)
	if _, err := isolate(&queue[0], t.Logf); err == nil {
		t.Fatal("missing revision accepted")
	}
}
func TestCacheScope(t *testing.T) {
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	dir := filepath.Join(data, "projects", "a")
	spec := model.ExecSpec{Dir: dir, ProjectID: "a", Env: map[string]string{}}
	files := []string{"requirements.yml"}
	key := func(runtime string) string { k, _ := dependencyKey(spec, files, runtime); return k }
	req := "collections:\n  - name: example.test\n    version: "
	fixture(t, dir, files[0], req+"1.2.3")
	original := key("A")
	if original == "" || original == key("B") {
		t.Fatal("runtime")
	}
	spec.ProjectID = "b"
	if key("A") == original {
		t.Fatal("scope")
	}
	spec.ProjectID = "a"
	spec.Env["ANSIBLE_GALAXY_SERVER_PRIVATE_TOKEN"] = "test"
	if key("A") != "" {
		t.Fatal("private")
	}
	spec.Env = nil
	for _, ver := range []string{"main", "'*'", "latest", "'>=1.2.0'", "1.2.3\n    source: https://example.com"} {
		fixture(t, dir, files[0], req+ver)
		if key("A") != "" {
			t.Fatal(ver)
		}
	}
	fixture(t, dir, files[0], req+"1.2.4")
	k, pins := dependencyKey(spec, files, "A")
	if k == "" || k == original {
		t.Fatal("version")
	}
	deps := t.TempDir()
	if capture(deps, pins) != nil {
		t.Fatal("partial cached")
	}
	path := "collections/ansible_collections/example/test/MANIFEST.json"
	fixture(t, deps, path, `{"collection_info":{"version":"1.2.4"}}`)
	b := capture(deps, pins)
	if b == nil {
		t.Fatal("missing capture")
	}
	var cache, other galaxyCache
	cache.publish(k, b)
	if hit, _, _ := other.lookup(k, false); hit != nil {
		t.Fatal("cross runner")
	}
	hit, _, _ := cache.lookup(k, false)
	if hit == nil {
		t.Fatal("miss")
	}
	if err := hit.restore(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if hit, _, _ := cache.lookup(k, true); hit != nil {
		t.Fatal("refresh")
	}
	cache.publish(k, b)
	b.used = time.Now().Add(-25 * time.Hour)
	if hit, _, _ := cache.lookup(k, false); hit != nil {
		t.Fatal("expired")
	}
}

func TestParallelInstalls(t *testing.T) {
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	dir := filepath.Join(data, "projects", "parallel")
	fixture(t, dir, "requirements.yml", "roles:\n  - name: example.test\n    version: 1.2.3\n")
	original := runtimeID
	runtimeID = func() string { return "test-runtime" }
	defer func() { runtimeID = original }()
	var c galaxyCache
	var installs atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		dst := t.TempDir()
		wg.Go(func() {
			spec := model.ExecSpec{Dir: dir, ProjectID: "parallel", Env: map[string]string{}}
			err := c.prepare(&spec, []string{"requirements.yml"}, dst, func(string) error {
				installs.Add(1)
				path := filepath.Join(dst, "roles/example.test/meta")
				if err := os.MkdirAll(path, 0700); err != nil {
					return err
				}
				return os.WriteFile(filepath.Join(path, ".galaxy_install_info"), []byte("version: 1.2.3"), 0600)
			}, t.Logf)
			if err != nil {
				t.Error(err)
			}
			if _, err := os.Stat(filepath.Join(dst, "roles/example.test/meta/.galaxy_install_info")); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if installs.Load() != 1 {
		t.Errorf("%d installations", installs.Load())
	}
}
