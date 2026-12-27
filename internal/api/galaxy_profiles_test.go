package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGalaxyProfiles(t *testing.T) {
	file := filepath.Join(t.TempDir(), "servers.json")
	t.Setenv("GALAXY_SERVERS_FILE", file)
	load := func(raw string) error {
		t.Helper()
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := profiles()
		return err
	}
	for _, raw := range []string{
		`{"a":{"url":"http://lab.test/"}}`,
		`{"a":{"url":"https://127.0.0.1/"}}`,
		`{"a":{"url":"https://user:pass@lab.test/"}}`,
		`{"a":{"url":"https://lab.test/","password":"one"}}`,
		`{"a":{"url":"https://lab.test/","username":"u","password":"pw","token":"both"}}`,
		`{"../":{"url":"https://lab.test/"}}`,
	} {
		if load(raw) == nil {
			t.Fatal("accepted invalid profile")
		}
	}
	if e := load(`{"demo":{"url":"https://hub.example.org/pulp_ansible/galaxy/demo/","username":"reader","password":"testSecret"},"another":{"url":"https://hub.example.org/private/","token":"otherSecret"}}`); e != nil {
		t.Fatal(e)
	}
	entries, _ := profiles()
	env := map[string]string{}
	entries["demo"].apply(env)
	if env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_USERNAME"] != "reader" || env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_PASSWORD"] != "testSecret" || env["ANSIBLE_GALAXY_SERVER_LIST"] != "ansible_ui" {
		t.Fatal("missing Basic credentials")
	}
	summary := new(Server).galaxySummary()
	raw, _ := json.Marshal(summary)
	if len(summary) != 2 || summary[1].Kind != "Pulp" || strings.Contains(string(raw), "Secret") || strings.Contains(string(raw), "reader") {
		t.Fatal("invalid public projection")
	}
}
