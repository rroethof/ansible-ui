package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

// Only an operator-mounted profile may supply a probe destination. The admin
// interface accepts its name and never sees the file or the credentials.
type galaxyProfile struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	Token    string `json:"token"`
	Monitor  bool   `json:"monitor"`
}

var invalidProfile = errors.New("invalid or missing Galaxy server profile")

func profiles() (map[string]galaxyProfile, error) {
	path := os.Getenv("GALAXY_SERVERS_FILE")
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	var entries map[string]galaxyProfile
	if err != nil || len(raw) > 65536 || json.Unmarshal(raw, &entries) != nil || len(entries) > 16 {
		return nil, invalidProfile
	}
	for id, p := range entries {
		u, err := url.Parse(p.URL)
		if !galaxyProjectID.MatchString(id) || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || u.RawPath != "" || !strings.HasSuffix(p.URL, "/") || strings.Contains(p.Username, ":") || strings.ContainsAny(p.Username+p.Password+p.Token, "\x00\r\n") || (p.Username == "") != (p.Password == "") || p.Username != "" && p.Token != "" {
			return nil, invalidProfile
		}
		if err := backendDestination(&model.SecretBackend{Address: p.URL}); err != nil {
			return nil, invalidProfile
		}
	}
	return entries, nil
}
func (p galaxyProfile) apply(env map[string]string) {
	const prefix = "ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_"
	env["ANSIBLE_GALAXY_SERVER_LIST"] = "ansible_ui"
	env[prefix+"URL"] = p.URL
	if p.Username != "" {
		env[prefix+"USERNAME"] = p.Username
		env[prefix+"PASSWORD"] = p.Password
	} else if p.Token != "" {
		env[prefix+"TOKEN"] = p.Token
	}
}

type galaxyItem struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Highest   struct {
		Version string `json:"version"`
	} `json:"highest_version"`
}
type galaxyReport struct {
	Name        string       `json:"name"`
	URL         string       `json:"url"`
	Kind        string       `json:"kind"`
	Auth        string       `json:"auth"`
	Checked     int64        `json:"checked"`
	Available   bool         `json:"available"`
	Count       int          `json:"count"`
	Collections []galaxyItem `json:"collections,omitempty"`
	Error       string       `json:"error,omitempty"`
	LastSync    int64        `json:"lastSync,omitempty"`
	FallbackAt  int64        `json:"fallbackAt,omitempty"`
	Origin      string       `json:"origin,omitempty"`
	Stale       bool         `json:"stale,omitempty"`
	SyncState   string       `json:"syncState,omitempty"`
}

func profileReport(name string, p galaxyProfile) galaxyReport {
	r := galaxyReport{Name: name, URL: p.URL, Kind: "Galaxy", Auth: "Anonymous"}
	if p.Username != "" {
		r.Auth = "Basic"
	} else if p.Token != "" {
		r.Auth = "Token"
	}
	if strings.Contains(p.URL, "/pulp_ansible/galaxy/") {
		r.Kind = "Pulp"
	}
	return r
}
func (p galaxyProfile) fetch(ctx context.Context, path string, out any) error {
	h := http.Header{"Accept": {"application/json"}}
	if p.Username != "" {
		h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(p.Username+":"+p.Password)))
	} else if p.Token != "" {
		h.Set("Authorization", "Token "+p.Token)
	}
	res, err := sendSecret(ctx, http.MethodGet, p.URL+path, nil, h)
	if err != nil {
		return errors.New("Check DNS, TLS trust and server connectivity")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Galaxy HTTP %d", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out) != nil {
		return errors.New("Invalid Galaxy response")
	}
	return nil
}
func probeProfile(ctx context.Context, p galaxyProfile, r *galaxyReport) error {
	var api struct {
		Versions map[string]string `json:"available_versions"`
	}
	if e := p.fetch(ctx, "api/", &api); e != nil {
		return e
	}
	if strings.Trim(api.Versions["v3"], "/") != "v3" {
		return errors.New("Galaxy API v3 not advertised")
	}
	var page struct {
		Meta struct {
			Count *int `json:"count"`
		} `json:"meta"`
		Data []galaxyItem `json:"data"`
	}
	if e := p.fetch(ctx, "api/v3/collections/?limit=100", &page); e != nil {
		return e
	}
	if page.Meta.Count == nil || page.Data == nil {
		return errors.New("Collection index unavailable")
	}
	r.Count = *page.Meta.Count
	r.Collections = page.Data
	r.Available = true
	return nil
}
func (s *Server) checkProfile(ctx context.Context, name string, p galaxyProfile) galaxyReport {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	r := profileReport(name, p)
	r.Checked = time.Now().Unix()
	if err := probeProfile(ctx, p, &r); err != nil {
		r.Error = err.Error()
	}
	s.galaxyReports.Store(name, r)
	return r
}
func (s *Server) galaxySummary() []galaxyReport {
	entries, _ := profiles()
	var result []galaxyReport
	for name, p := range entries {
		r := profileReport(name, p)
		if v, ok := s.galaxyReports.Load(name); ok && v.(galaxyReport).URL == p.URL {
			r = v.(galaxyReport)
		}
		if raw, e := os.ReadFile("/run/aui-galaxy/" + name + ".json"); e == nil && len(raw) < 4096 {
			var sync struct {
				Success  int64
				Fallback int64
				Origin   string
				State    string
			}
			if json.Unmarshal(raw, &sync) == nil {
				r.LastSync = sync.Success
				r.Stale = sync.Success == 0 || time.Now().Unix()-sync.Success > 48*3600
				if sync.Fallback > sync.Success && (sync.Origin == "github" || sync.Origin == "manual") {
					r.FallbackAt, r.Origin = sync.Fallback, sync.Origin
				}
				r.SyncState = sync.State
			}
		}
		result = append(result, r)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
func (s *Server) monitorGalaxy(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		entries, _ := profiles()
		for name, p := range entries {
			if p.Monitor && ctx.Err() == nil {
				s.checkProfile(ctx, name, p)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (s *Server) handleGalaxyTest(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	entries, err := profiles()
	if err != nil || decodeJSON(r, &in) != nil || entries[in.Name].URL == "" {
		writeErr(w, 400, invalidProfile.Error())
		return
	}
	result := s.checkProfile(r.Context(), in.Name, entries[in.Name])
	s.recordActivity(r.Context(), s.actor(r.Context()), "galaxy.connectionTest", in.Name, fmt.Sprintf("available=%t", result.Available))
	writeJSON(w, 200, result)
}
