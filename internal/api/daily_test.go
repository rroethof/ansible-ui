package api

import (
	"encoding/json"
	"github.com/rroethof/ansible-ui/internal/model"
	"strings"
	"testing"
)

func TestDailySafeRecap(t *testing.T) {
	raw := []byte(`TASK [secret-value] ***
changed: [demo]
TASK [secret-value] ***
fatal: [demo]: FAILED! => {"msg":"secret-value"}
PLAY RECAP ***
demo : ok=1 changed=1 unreachable=0 failed=1 skipped=0 rescued=0 ignored=0
`)
	hosts, changes := dailyRecap(raw)
	if len(hosts) != 1 || hosts[0].Failure == nil || hosts[0].Failure.Line != 3 || hosts[0].Line != 6 || len(changes) != 1 || changes[0].Number != 1 {
		t.Fatal(hosts, changes)
	}
	if h, _ := dailyRecap(append(raw, raw...)); h != nil {
		t.Fatal("ambiguous recap")
	}
	run := &model.Run{Limit: "token=secret-value", ExtraVars: map[string]any{"password": "secret-value"}, Commit: "secret-value"}
	data, _ := json.Marshal(comparison(run, raw))
	if strings.Contains(string(data), "secret-value") {
		t.Fatal("sensitive output in comparison")
	}
}
