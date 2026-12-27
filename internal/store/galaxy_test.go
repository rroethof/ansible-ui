package store

import (
	"context"
	"strings"
	"testing"
)

func TestGalaxyOneShot(t *testing.T) {
	s := isolatedStore(t)
	ctx := context.Background()
	if err := s.SetSetting(ctx, "galaxy.policy", `{"mode":"prefer-cache","schedules":{"one":"@warm","two":"0 5 * * *"}}`); err != nil {
		t.Fatal(err)
	}
	if !s.ClaimGalaxyRefresh(ctx, "one", "2026-12-27T00:00:00Z") || s.ClaimGalaxyRefresh(ctx, "one", "2026-12-27T00:00:00Z") {
		t.Fatal("duplicate claim")
	}
	if err := s.SetSetting(ctx, "galaxy.warming.one", "run"); err != nil {
		t.Fatal(err)
	}
	if s.CompleteGalaxyWarmup(ctx, "one", "other") || !s.CompleteGalaxyWarmup(ctx, "one", "run") {
		t.Fatal("completion")
	}
	v, _, err := s.GetSetting(ctx, "galaxy.policy")
	if err != nil || strings.Contains(v, "@warm") || !strings.Contains(v, "two") {
		t.Fatal(v, err)
	}
}
