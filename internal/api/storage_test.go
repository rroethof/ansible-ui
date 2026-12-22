package api

import (
	"strings"
	"testing"
)

func TestStorageProjection(t *testing.T) {
	const raw = `{"schemaVersion":1,"observedAt":2000,"backupAt":1980,"unknown":[],"filesystems":[{"roles":["docker","database","data","backups"],"freeBytes":50,"totalBytes":100},{"roles":["containerd"],"freeBytes":15,"totalBytes":100,"freeInodes":5,"totalInodes":100}]}`
	s := parseStorage([]byte(raw), 2010)
	if s.Fresh != 1 || *s.Age != 30 || len(s.Filesystems) != 2 || s.Filesystems[0].Low != 0 || s.Filesystems[1].Low != 1 {
		t.Fatal(s)
	}
	var b strings.Builder
	storageMetrics(&b, s)
	for _, want := range []string{"ansibleui_backup_age_seconds 30", `ansibleui_storage_low{roles="containerd"} 1`, "docker_database_data_backups"} {
		if !strings.Contains(b.String(), want) {
			t.Fatal(b.String())
		}
	}
	for _, v := range []string{"null", strings.Replace(raw, "containerd", "docker", 1), strings.Replace(raw, "containerd", "invalid", 1), strings.Replace(raw, "2000", "1000", 1), raw + strings.Repeat(" ", 8192)} {
		if parseStorage([]byte(v), 2010).Fresh != 0 {
			t.Fatal("accepted invalid sample")
		}
	}
}
