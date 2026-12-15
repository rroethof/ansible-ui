package runner

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestInventoryPreviewSkipsVaultVariables(t *testing.T) {
	if _, err := exec.LookPath("ansible-inventory"); err != nil {
		t.Skip("requires ansible-inventory")
	}
	data := t.TempDir()
	t.Setenv("DATA_DIR", data)
	dir := filepath.Join(data, "projects", "test")
	for path, body := range map[string]string{
		"inventories/test.yml":            "all:\n  children:\n    web:\n      hosts:\n        web01:\n        web02:\n",
		"inventories/group_vars/all.yml":  "$ANSIBLE_VAULT;1.1;AES256\n31323334\n",
		"inventories/host_vars/web01.yml": "preview_should_skip: true\n",
	} {
		file := filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("ANSIBLE_VARS_ENABLED", "host_group_vars")
	t.Setenv("ANSIBLE_RUN_VARS_PLUGINS", "start")
	res := ListInventory(model.InventoryListSpec{Dir: dir, InventoryArg: "inventories/test.yml"})
	if res.Error != "" {
		t.Fatal(res.Error)
	}
	var groups map[string]struct{ Hosts []string }
	if err := json.Unmarshal([]byte(res.JSON), &groups); err != nil {
		t.Fatal(err)
	}
	if strings.Join(groups["web"].Hosts, ",") != "web01,web02" || strings.Contains(res.JSON, "preview_should_skip") {
		t.Fatal("expected inventory hosts without host variables")
	}
}
