package api

import (
	"strings"
	"testing"
)

func TestIncidentCoverage(t *testing.T) {
	header := "PLAY RECAP ************\n"
	row := " : ok=1 changed=0 unreachable=0 failed=0 skipped=0 rescued=0 ignored=0\n"
	good := header + "a" + row + "b" + row
	hash := func(raw, status string) string { return incidentCoverage([]byte(raw), parseRecap([]byte(raw)), status) }
	full := hash(good, "success")
	if full == "" || full != hash(header+"b"+row+"a"+row, "success") || full != hash(strings.Replace(good, "failed=0", "failed=1", 1), "failed") {
		t.Fatal("coverage mismatch")
	}
	if full == hash(header+"a"+row, "success") {
		t.Fatal("subset")
	}
	for _, bad := range []string{"", good + good, header + "a" + row + "a" + row, strings.Replace(good, "ignored=0", "ignored=1", 1), strings.Replace(good, "ok=1", "ok=0", 1), strings.Replace(good, "failed=0", "failed=1", 1)} {
		if hash(bad, "success") != "" {
			t.Fatal(bad)
		}
	}
}
