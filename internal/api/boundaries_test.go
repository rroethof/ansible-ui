package api

import (
	"archive/tar"
	"bytes"
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/rroethof/ansible-ui/internal/model"
)

func TestBackendDestinations(t *testing.T) {
	for _, tc := range []struct {
		url     string
		allowed bool
	}{
		{"https://vault.internal:8200", true}, {"https://conjur.example:8443/path", true},
		{"http://vault.example", false}, {"https://localhost", false}, {"https://127.0.0.1", false},
		{"https://[::1]", false}, {"https://vault.local:22", false}, {"https://user@vault.example", false},
	} {
		b := model.SecretBackend{Type: model.SecretBackendVault, Address: tc.url}
		if (backendDestination(&b) == nil) != tc.allowed {
			t.Errorf("unexpected policy for %s", tc.url)
		}
	}
	for _, raw := range []string{"127.0.0.1", "::1", "169.254.1.1", "::ffff:127.0.0.1", "::", "fe80::1", "fd00:ec2::254"} {
		if backendIP(netip.MustParseAddr(raw)) {
			t.Errorf("unexpected allowed IP %s", raw)
		}
	}
	if !backendIP(netip.MustParseAddr("10.2.3.4")) {
		t.Fatal("internal unicast should be allowed")
	}
	a := model.SecretBackend{Type: "vault", Address: "https://first.example"}
	b := a
	b.Address = "https://second.example"
	if sameBackend(&a, &b) {
		t.Fatal("credential cannot follow a destination change")
	}
	if rejectRedirect(nil, nil) == nil {
		t.Fatal("redirect allowed")
	}
}

func TestProjectArchiveRoot(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, s := range []string{"", "..", "/absolute", "../outside", ".git/config", "dir/../x"} {
		if _, err := projectPath(s); err == nil {
			t.Errorf("unexpected valid path %q", s)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	if err := writeArchiveFile(root, "link/file", bytes.NewBufferString("test")); err == nil {
		t.Fatal("write outside root allowed")
	}
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "nested/file.yml", Size: 2, Mode: 0600}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	n, err := extractTar(tar.NewReader(&buf), root)
	if err != nil || n != 1 {
		t.Fatalf("extract %d %v", n, err)
	}
	if b, err := root.ReadFile("nested/file.yml"); err != nil || string(b) != "ok" {
		t.Fatal("missing archive entry")
	}
}

func TestSecretRequestRejectsLocalDestinations(t *testing.T) {
	for _, endpoint := range []string{"http://example.org", "https://127.0.0.1", "https://[::1]", "https://example.org:25"} {
		if _, err := sendSecret(t.Context(), "GET", endpoint, nil, nil); err == nil {
			t.Errorf("unexpected accepted endpoint %s", endpoint)
		}
	}
}
