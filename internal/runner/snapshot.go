package runner

import (
	"errors"
	"fmt"
	"github.com/rroethof/ansible-ui/internal/model"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var objectID = regexp.MustCompile(`^(?:[a-f0-9]{40}|[a-f0-9]{64})$`)

// Use a private index. Neither the branch nor the shared working tree is read
// during checkout. This also keeps origin credentials out of the run directory.
func checkoutRevision(repo, dst, revision string) (string, error) {
	if !objectID.MatchString(revision) {
		return "", errors.New("missing or invalid launch revision")
	}
	cmd := gitCommand("-C", repo, "rev-parse", "--verify", revision+"^{commit}")
	actual, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(actual)) != revision {
		return "", fmt.Errorf("launch revision %s unavailable on runner; sync the repository and launch again", revision)
	}
	defer os.Remove(dst + ".index")
	for _, args := range [][]string{{"read-tree", revision}, {"checkout-index", "--all", "--force"}} {
		c := gitCommand(append([]string{"--git-dir=" + filepath.Join(repo, ".git"), "--work-tree=" + dst}, args...)...)
		c.Dir = dst
		c.Env = append(os.Environ(), "GIT_INDEX_FILE="+dst+".index")
		if err := c.Run(); err != nil {
			return "", fmt.Errorf("checkout of %s failed: %w", revision, err)
		}
	}
	return revision, nil
}

func isolate(spec *model.ExecSpec, log func(string, ...any)) (func(), error) {
	parent := filepath.Join(filepath.Dir(reposRoot()), "projects")
	if err := os.MkdirAll(parent, 0700); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(parent, ".job-")
	if err != nil {
		return nil, err
	}
	cleanup := func() { os.RemoveAll(tmp) }
	ok := false
	defer func() {
		if !ok {
			cleanup()
		}
	}()
	dst := tmp
	rel, _ := filepath.Rel(reposRoot(), spec.Dir)
	if filepath.IsLocal(rel) && rel != "." {
		id, sub, _ := strings.Cut(rel, "/")
		actual, err := checkoutRevision(filepath.Join(reposRoot(), id), tmp, spec.Revision)
		if err != nil {
			return nil, err
		}
		log("Git runner revision %s", actual)
		dst = filepath.Join(tmp, sub)
	} else {
		// Exclude temporary inventories belonging to other jobs.
		src, err := workspace(spec.Dir)
		if err != nil {
			return nil, err
		}
		defer src.Close()
		err = fs.WalkDir(src.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(d.Name(), ".aui-inv-") || d.Name() == ".git" {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			target := filepath.Join(dst, path)
			if d.IsDir() {
				return os.MkdirAll(target, 0700)
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("unsupported local workspace entry %s", path)
			}
			data, err := src.ReadFile(path)
			if err != nil {
				return err
			}
			st, err := d.Info()
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0600|st.Mode()&0111)
		})
		if err != nil {
			return nil, err
		}
	}
	root, err := os.OpenRoot(tmp)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	sub, err := filepath.Rel(tmp, dst)
	if err != nil {
		return nil, err
	}
	project, err := root.OpenRoot(sub)
	if err != nil {
		return nil, err
	}
	defer project.Close()
	if spec.InlineInventory != nil || strings.HasPrefix(spec.Inventory, ".aui-inv-") {
		if spec.InlineInventory == nil || filepath.Base(spec.Inventory) != spec.Inventory {
			return nil, errors.New("inline inventory unavailable; launch again")
		}
		file, err := project.OpenFile(spec.Inventory, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, err
		}
		_, err = file.Write(spec.InlineInventory)
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			return nil, errors.New("writing inventory failed")
		}
	}
	if spec.DynamicInventory {
		if err := project.Chmod(spec.Inventory, 0700); err != nil {
			return nil, err
		}
	}
	if spec.Env == nil {
		spec.Env = map[string]string{}
	}
	if spec.Env["ANSIBLE_CONFIG"] == filepath.Join(spec.Dir, "ansible.cfg") {
		spec.Env["ANSIBLE_CONFIG"] = filepath.Join(dst, "ansible.cfg")
	}
	spec.Dir = dst
	ok = true
	return cleanup, nil
}
