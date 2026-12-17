package api

import (
	"slices"
	"strings"
	"testing"
)

func TestRetryRecap(t *testing.T) {
	output := []byte("fatal: [ignored]: FAILED!\r\nPLAY RECAP ************\r\n" +
		"\x1b[31mweb-01 : ok=1 changed=0 unreachable=0 failed=1 skipped=0 rescued=0 ignored=0\x1b[0m\r\n" +
		"db : ok=0 changed=0 unreachable=1 failed=0 skipped=0 rescued=0 ignored=0\n" +
		"skipped : ok=0 changed=0 unreachable=0 failed=0 skipped=1 rescued=0 ignored=0\n" +
		"ignored : ok=1 changed=0 unreachable=0 failed=0 skipped=0 rescued=1 ignored=1\n")
	f, u := retryHosts(output, parseRecap(output))
	if !slices.Equal(f, []string{"web-01"}) || !slices.Equal(u, []string{"db"}) {
		t.Fatal(f, u)
	}
	for _, change := range []string{"db", "all", "*", "a,b", "!danger", "@file", "[group]"} {
		invalid := []byte(strings.Replace(string(output), "web-01", change, 1))
		f, u = retryHosts(invalid, parseRecap(invalid))
		if len(f)+len(u) > 0 {
			t.Fatal(change)
		}
	}
	for _, invalid := range [][]byte{append(output, output...), output[:30], []byte("fatal: [host]: FAILED!")} {
		f, u = retryHosts(invalid, parseRecap(output))
		if len(f)+len(u) > 0 {
			t.Fatal("ambiguous retry")
		}
	}
}
