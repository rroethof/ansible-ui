package api

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"time"
)

// This optional, read-only mount contains just the host collector's projection.
const storageFile = "/run/ansible-ui-storage/status.json"

type filesystemSample struct {
	Roles       []string `json:"roles"`
	ID          string   `json:"id"`
	Free        uint64   `json:"freeBytes"`
	Total       uint64   `json:"totalBytes"`
	FreeInodes  uint64   `json:"freeInodes"`
	TotalInodes uint64   `json:"totalInodes"`
	Low         int      `json:"low"`
}
type storageSample struct {
	Version     int                `json:"schemaVersion"`
	Observed    int64              `json:"observedAt"`
	Backup      *int64             `json:"backupAt"`
	Age         *int64             `json:"backupAgeSeconds"`
	Unknown     []string           `json:"unknown"`
	Filesystems []filesystemSample `json:"filesystems"`
	Fresh       int                `json:"fresh"`
}

func unavailableStorage() storageSample {
	return storageSample{Filesystems: []filesystemSample{}, Unknown: []string{"docker", "containerd", "database", "data", "backups"}}
}
func hostStorage() storageSample {
	f, err := os.Open(storageFile)
	if err != nil {
		return unavailableStorage()
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 8193))
	if err != nil {
		return unavailableStorage()
	}
	return parseStorage(raw, time.Now().Unix())
}
func parseStorage(raw []byte, now int64) storageSample {
	bad := unavailableStorage()
	var v storageSample
	if len(raw) > 8192 || json.Unmarshal(raw, &v) != nil || v.Version != 1 || v.Observed <= 0 || v.Observed > now || now-v.Observed > 900 || v.Filesystems == nil || v.Unknown == nil {
		return bad
	}
	roles := map[string]bool{}
	for _, role := range bad.Unknown {
		roles[role] = true
	}
	take := func(role string) bool {
		if !roles[role] {
			return false
		}
		delete(roles, role)
		return true
	}
	for _, role := range v.Unknown {
		if !take(role) {
			return bad
		}
	}
	for i := range v.Filesystems {
		f := &v.Filesystems[i]
		if len(f.Roles) == 0 || f.Total == 0 || f.Free > f.Total || f.FreeInodes > f.TotalInodes {
			return bad
		}
		for _, role := range f.Roles {
			if !take(role) {
				return bad
			}
		}
		f.ID = strings.Join(f.Roles, "_")
		f.Low = 0
		if float64(f.Free)/float64(f.Total) <= 0.15 || f.TotalInodes > 0 && float64(f.FreeInodes)/float64(f.TotalInodes) <= 0.15 {
			f.Low = 1
		}
	}
	if len(roles) != 0 {
		return bad
	}
	v.Age = nil
	if v.Backup != nil {
		if *v.Backup <= 0 || *v.Backup > v.Observed {
			return bad
		}
		age := now - *v.Backup
		v.Age = &age
	}
	v.Fresh = 1
	return v
}
func storageMetrics(b *strings.Builder, v storageSample) {
	line(b, "ansibleui_storage_fresh", nil, float64(v.Fresh))
	if v.Fresh == 0 {
		return
	}
	line(b, "ansibleui_storage_unknown_roles", nil, float64(len(v.Unknown)))
	if v.Age != nil {
		line(b, "ansibleui_backup_age_seconds", nil, float64(*v.Age))
	}
	for _, f := range v.Filesystems {
		labels := map[string]string{"roles": f.ID}
		line(b, "ansibleui_storage_free_bytes", labels, float64(f.Free))
		line(b, "ansibleui_storage_total_bytes", labels, float64(f.Total))
		line(b, "ansibleui_storage_low", labels, float64(f.Low))
		if f.TotalInodes > 0 {
			line(b, "ansibleui_storage_free_inodes", labels, float64(f.FreeInodes))
			line(b, "ansibleui_storage_total_inodes", labels, float64(f.TotalInodes))
		}
	}
}
