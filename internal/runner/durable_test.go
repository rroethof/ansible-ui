package runner

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestManagedIdentity(t *testing.T) {
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	t.Setenv("GALAXY_CACHE_DIR", t.TempDir())
	original := runtimeID
	runtimeID = func() string { return "mock 2.20" }
	defer func() { runtimeID = original }()
	dir := filepath.Join(data, "projects", "one")
	s := model.ExecSpec{ProjectID: "one", GalaxyMode: "offline", GalaxyKey: bytes.Repeat([]byte{1}, 32), Dir: dir, Env: map[string]string{}}
	files := []string{"requirements.yml"}
	fixture(t, dir, files[0], "collections:\n - name: test.example\n")
	key := func() string {
		p, err := planDependencies(s, files)
		if err != nil {
			t.Fatal(err)
		}
		return p.key
	}
	first := key()
	s.ProjectID = "two"
	if first == key() {
		t.Fatal("cross-project reuse")
	}
	s.ProjectID = "one"
	s.Env["ANSIBLE_GALAXY_SERVER_LIST"] = "ansible_ui"
	s.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_URL"] = "https://galaxy.example.invalid/api/galaxy/"
	if first == key() {
		t.Fatal("source ignored")
	}
	s.Env = map[string]string{}
	fixture(t, dir, files[0], "collections:\n - name: test.example\n   version: 2.0.0\n")
	if first == key() {
		t.Fatal("version ignored")
	}
	var cache galaxyCache
	install := func(string) error { t.Fatal("offline attempted network"); return nil }
	if e := cache.prepare(&s, files, t.TempDir(), install, t.Logf); e == nil {
		t.Fatal("offline miss succeeded")
	}
	b := &bundle{files: []depFile{{"roles/demo/task", []byte("trusted contents"), 0600}}}
	save := func() {
		if err := saveGeneration(s.GalaxyKey, key(), b, map[string]string{"demo": "2.0.0"}); err != nil {
			t.Fatal(err)
		}
	}
	save()
	dst := t.TempDir()
	if err := cache.prepare(&s, files, dst, install, t.Logf); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cacheDir(), key()+".bundle")
	raw, err := os.ReadFile(path)
	if err != nil || bytes.Contains(raw, []byte("trusted contents")) {
		t.Fatal("bundle not encrypted")
	}
	if _, err := loadGeneration(make([]byte, 32), key()); err == nil {
		t.Fatal("wrong key")
	}
	s.GalaxyMode = "prefer-cache"
	s.RefreshGalaxy = true
	if err := cache.prepare(&s, files, t.TempDir(), func(string) error { return errors.New("HTTP 503") }, t.Logf); err == nil {
		t.Fatal("refresh succeeded")
	}
	if _, err := loadGeneration(s.GalaxyKey, key()); err != nil {
		t.Fatal("last generation lost")
	}
	var wg sync.WaitGroup
	id := key()
	for range 4 {
		wg.Go(func() {
			for range 10 {
				if _, e := loadGeneration(s.GalaxyKey, id); e != nil {
					t.Error(e)
				}
			}
		})
	}
	for range 5 {
		save()
	}
	wg.Wait()
	if err = os.WriteFile(path, raw[:len(raw)/2], 0600); err != nil {
		t.Fatal(err)
	}
	s.RefreshGalaxy = false
	if err := cache.prepare(&s, files, t.TempDir(), install, t.Logf); !errors.Is(err, errBundle) {
		t.Fatal(err)
	}
}
func TestTransientGalaxy(t *testing.T) {
	for _, msg := range []string{"HTTP Code: 503", "HTTP Error 429", "HTTP 500", "HTTP 502", "HTTP 504", "Temporary failure in name resolution", "connection timed out"} {
		if _, ok := transient(msg); !ok {
			t.Error(msg)
		}
	}
	for _, msg := range []string{"TLS error HTTP 503", "HTTP 401", "signature invalid", "HTTP 503 Retry-After: 100"} {
		if _, ok := transient(msg); ok {
			t.Error(msg)
		}
	}
	if d, ok := transient(strings.Join([]string{"HTTP 429", "Retry-After: 5"}, "\n")); !ok || d != 5*time.Second {
		t.Fatal(d)
	}
}

func TestManagedOptionalVersions(t *testing.T) {
	plan := dependencyPlan{inputs: []lockInput{{
		Collections: []pin{{Name: "demo.tools"}, {Name: "demo.fixed", Version: "1.2.3"}},
		Roles:       []gitRole{{Name: "demo.role"}},
	}}}
	err := plan.installFiles(model.ExecSpec{}, func(path string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Count(string(data), "version:") != 1 || !strings.Contains(string(data), "version: 1.2.3") || !strings.Contains(string(data), "demo.tools") || !strings.Contains(string(data), "demo.role") {
			t.Fatalf("unexpected requirements: %s", data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
