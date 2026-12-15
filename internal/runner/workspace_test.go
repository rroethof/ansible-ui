package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWorkspaceAndInlineInventory(t *testing.T) {
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	dir := filepath.Join(data, "repos", "repo_test", "subdir")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{data, filepath.Join(data, "repos"), os.TempDir(), filepath.Join(data, "ssh")} {
		if r, err := workspace(bad); err == nil {
			r.Close()
			t.Errorf("accepted %q", bad)
		}
	}
	root, err := workspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if root.dir != dir {
		t.Fatalf("got %s, expected %s", root.dir, dir)
	}
	first, err := inlineInventory(root.Root, "one")
	if err != nil {
		t.Fatal(err)
	}
	second, err := inlineInventory(root.Root, "two")
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("inventory reused")
	}
	info, err := root.Stat(first)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("inventory permissions")
	}
}

func TestGitInputs(t *testing.T) {
	for _, s := range []string{"git@forgejo.example:admin/project.git", "https://example.org/org/repo.git", "ssh://git@forgejo.example:2222/org/repo"} {
		if !validRemote(s) {
			t.Errorf("valid remote rejected: %s", s)
		}
	}
	for _, s := range []string{"", "-option", "file:///tmp/repo", "relative/path"} {
		if validRemote(s) {
			t.Errorf("unexpected remote %s", s)
		}
	}
	if !validRef("release/v0.1.2") || validRef("-option") || validRef("../main") {
		t.Fatal("unexpected ref handling")
	}
	if !validEditPath("playbooks/example.yml") || validEditPath(".git/config") || validEditPath("../x") {
		t.Fatal("unexpected edit path")
	}
}

func TestGitStageLiteralFilename(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	dir := t.TempDir()
	cmd := gitCommand("init", "-q")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	const name = "playbook [one].yaml"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := stageGitFile(dir, os.Environ(), name); err != nil {
		t.Fatalf("stage: %v %s", err, out)
	}
	cmd = gitCommand("ls-files", "-z")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil || string(out) != name+"\x00" {
		t.Fatal("unexpected staged path")
	}

	if _, err := commitGitChanges(dir, os.Environ(), "bad\nname", "a@example.org", "test"); err == nil {
		t.Fatal("accepted newline in author")
	}
	if out, err := commitGitChanges(dir, os.Environ(), "Test Author", "a@example.org", "--amend"); err != nil {
		t.Fatalf("commit: %v %s", err, out)
	}
	cmd = gitCommand("log", "-1", "--format=%an|%ae|%s")
	cmd.Dir = dir
	if out, err := cmd.Output(); err != nil || string(out) != "Test Author|a@example.org|--amend\n" {
		t.Fatalf("unexpected commit: %v %s", err, out)
	}
}
