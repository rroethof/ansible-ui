package api

import (
	"github.com/rroethof/ansible-ui/internal/store"
	"testing"
)

func TestDirectoryPreview(t *testing.T) {
	rules := []store.DirectoryRule{{Group: "CN=Team", Role: "editor"}, {Group: "CN=Operations", Role: "admin"}}
	users := []store.DirectoryUser{{Username: "one", Local: "viewer"}, {Username: "two", Mapped: "admin"}}
	rows, err := previewDirectory(users, rules, "private", func(name string) ([]string, error) {
		if name == "one" {
			return []string{"cn=operations", "cn=team"}, nil
		}
		return nil, nil
	})
	if err != nil || len(rows) != 2 || rows[0].Proposed != "editor" || !rows[0].Conflict || rows[0].Effective.Role != "viewer" || rows[1].Effective.Role != "" {
		t.Fatal(rows, err)
	}
	rows, err = previewDirectory(users, rules, "internal", func(name string) ([]string, error) {
		if name == "two" {
			return nil, errLDAPUnavailable
		}
		return []string{"CN=Team"}, nil
	})
	if err == nil || rows != nil {
		t.Fatal("partial lookup must abort")
	}
}
