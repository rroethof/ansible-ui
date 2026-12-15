package version

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

func TestReleaseMatchesChangelogAndDemo(t *testing.T) {
	notes, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^## ([0-9]+\.[0-9]+\.[0-9]+) - `).FindSubmatch(notes)
	if match == nil || "v"+string(match[1]) != Release {
		t.Fatalf("update Release (%s) to match the latest changelog entry", Release)
	}
	data, err := os.ReadFile("../../web/package.json")
	if err != nil {
		t.Fatal(err)
	}
	var pkg struct{ Version string }
	if err := json.Unmarshal(data, &pkg); err != nil {
		t.Fatal(err)
	}
	if "v"+pkg.Version != Release {
		t.Fatalf("web version %s differs from %s", pkg.Version, Release)
	}
}
