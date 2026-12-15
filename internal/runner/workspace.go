package runner

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Keep the checked working directory separately. On Go 1.25 a nested
// os.Root.Name can return only the final component.
type workRoot struct {
	*os.Root
	dir string
}

// Only projects and repository checkouts can be received as working directories.
func workspace(dir string) (*workRoot, error) {
	data := os.Getenv("DATA_DIR")
	if data == "" {
		data = "/data"
	}
	rel, err := filepath.Rel(data, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return nil, errors.New("invalid working directory")
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 || (parts[0] != "repos" && parts[0] != "projects") {
		return nil, errors.New("invalid project directory")
	}
	parent, err := os.OpenRoot(filepath.Join(data, parts[0]))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	entry, err := parent.Lstat(parts[1])
	if err != nil || !entry.IsDir() {
		return nil, errors.New("project directory unavailable")
	}
	project, err := parent.OpenRoot(parts[1])
	if err != nil {
		return nil, err
	}
	if len(parts) > 2 {
		defer project.Close()
		project, err = project.OpenRoot(filepath.Join(parts[2:]...))
		if err != nil {
			return nil, err
		}
	}
	return &workRoot{Root: project, dir: filepath.Join(data, rel)}, nil
}

// Create a private, unique inventory beside group_vars without trusting a client filename.
func inlineInventory(root *os.Root, content string) (string, error) {
	name := ".aui-inv-" + rand.Text()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = file.WriteString(content)
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = root.Remove(name)
		return "", err
	}
	return name, nil
}
