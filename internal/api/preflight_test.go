package api

import (
	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
	"testing"
	"time"
)

func TestPreflightRunner(t *testing.T) {
	now := time.Now()
	r := &model.Runner{Builtin: true, Version: appVersion, LastSeenAt: &now}
	if got := runnerReport(r, now); got.Compatibility != "unknown" || got.Free != nil {
		t.Fatal(got)
	}
	r.Health = model.RunnerHealth{Version: appVersion, Free: 0}
	if got := runnerReport(r, now); got.Compatibility != "match" || got.Free == nil || *got.Free != 0 {
		t.Fatal(got)
	}
	r.Health.Version = "v0.0.1"
	r.Health.Free = -1
	if got := runnerReport(r, now); got.Compatibility != "mismatch" || got.Free != nil {
		t.Fatal(got)
	}
	if got := runnerReport(r, now.Add(time.Hour)); got.Compatibility != "unknown" || got.Online || got.Free != nil {
		t.Fatal(got)
	}
}

func TestRecoveryInputs(t *testing.T) {
	now := time.Now()
	valid := store.RecoveryCheck{Kind: "restore", Outcome: "passed", Observed: now, Version: appVersion}
	if !validCheck(valid, now) {
		t.Fatal("valid record rejected")
	}
	for _, change := range []func(*store.RecoveryCheck){
		func(c *store.RecoveryCheck) { c.Kind = "upload" },
		func(c *store.RecoveryCheck) { c.Outcome = "ok" },
		func(c *store.RecoveryCheck) { c.Observed = now.Add(time.Hour) },
		func(c *store.RecoveryCheck) { c.Version = "latest" },
	} {
		c := valid
		change(&c)
		if validCheck(c, now) {
			t.Fatal(c)
		}
	}
}
