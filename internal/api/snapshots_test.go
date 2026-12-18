package api

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestInventoryProjection(t *testing.T) {
	a, e := parseAnsibleInventory(`{"_meta":{"hostvars":{"app":{"password":"secret-marker"}}},"web":{"hosts":["app","gone"],"vars":{"key":"secret-marker"}},"parent":{"children":["web"]}}`)
	if e != nil {
		t.Fatal(e)
	}
	b, e := parseAnsibleInventory(`{"db":{"hosts":["app","new2","new1"]},"parent":{"children":["db"]}}`)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), "secret-marker") {
		t.Fatal("variable leaked")
	}
	d := compareMembership(a.Groups, b.Groups)
	if !slices.Equal(d.Added, []string{"new1", "new2"}) || !slices.Equal(d.Removed, []string{"gone"}) || len(d.Changed) != 1 || d.Changed[0].Before[0] != "web" || d.Changed[0].After[0] != "db" || len(d.Groups) != 3 {
		t.Fatal(d)
	}
	for _, bad := range []string{"null", `{"web":{"hosts":42}}`, `{"web":{"children":["missing"]}}`} {
		if _, e := parseAnsibleInventory(bad); e == nil {
			t.Fatal(bad)
		}
	}
}
