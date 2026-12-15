package runner

import (
	"strings"
	"testing"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestHostKeyChecking(t *testing.T) {
	const key = "ANSIBLE_HOST_KEY_CHECKING"
	for input, want := range map[string]string{"": "False", "False": "False", "off": "False", "true": "True", "1": "True", "invalid": "True"} {
		t.Setenv(key, input)
		env := buildEnv(model.ExecSpec{Env: map[string]string{key: "job"}})
		count := 0
		for _, e := range env {
			if strings.HasPrefix(e, key+"=") {
				count++
				if e != key+"="+want {
					t.Errorf("%q: got %s, want %s", input, e, want)
				}
			}
		}
		if count != 1 {
			t.Errorf("got %d entries", count)
		}
	}
}
