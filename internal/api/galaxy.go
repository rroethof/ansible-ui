package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"github.com/rroethof/ansible-ui/internal/model"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/notify"
)

// Private Ansible Galaxy / Automation Hub auth: an admin sets a galaxy server
// URL + token (+ optional extra `ansible-galaxy` CLI args). At run time the
// token is injected as ANSIBLE_GALAXY_SERVER_* env so the runner's
// `ansible-galaxy install -r requirements.yml` authenticates to the private server.

const (
	settingGalaxyURL     = "galaxy.server_url"
	settingGalaxyToken   = "galaxy.token"
	settingGalaxyCLIArgs = "galaxy.cli_args"
	settingNotifyProxy   = "notify.proxy_url"
)

// handleGetNotifyProxy / handleSetNotifyProxy manage the outbound proxy used for
// notification egress (alert-proxy: route chat/webhook alerts through a corporate
// proxy in restricted networks). http/https/socks5 URLs are accepted.
func (s *Server) handleGetNotifyProxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	v, _, _ := s.store.GetSetting(r.Context(), settingNotifyProxy)
	writeJSON(w, http.StatusOK, map[string]string{"proxyUrl": v})
}

func (s *Server) handleSetNotifyProxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct {
		ProxyURL string `json:"proxyUrl"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	in.ProxyURL = strings.TrimSpace(in.ProxyURL)
	if err := notify.SetProxy(in.ProxyURL); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid proxy url: "+err.Error())
		return
	}
	_ = s.store.SetSetting(r.Context(), settingNotifyProxy, in.ProxyURL)
	s.recordActivity(r.Context(), s.actor(r.Context()), "notify.proxyUpdated", "", "")
	writeJSON(w, http.StatusOK, map[string]string{"proxyUrl": in.ProxyURL})
}

type galaxyPolicy struct {
	Server    string            `json:"server,omitempty"`
	Sources   map[string]string `json:"sources,omitempty"`
	Schedules map[string]string `json:"schedules,omitempty"`
	Mode      string            `json:"mode"`
	Projects  map[string]string `json:"projects"`
}
type galaxyConfig struct {
	Servers   []galaxyReport `json:"servers,omitempty"`
	Policy    *galaxyPolicy  `json:"policy,omitempty"`
	ServerURL string         `json:"serverUrl"`
	TokenSet  bool           `json:"tokenSet,omitempty"`
	KeepToken bool           `json:"keepToken,omitempty"`
	Token     string         `json:"token"`
	CLIArgs   string         `json:"cliArgs"`
}

func (s *Server) handleGetGalaxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	get := func(k string) string { v, _, _ := s.store.GetSetting(r.Context(), k); return v }
	policy, err := s.readGalaxyPolicy(r.Context())
	if err != nil {
		writeErr(w, 500, "Galaxy policy unavailable")
		return
	}
	writeJSON(w, http.StatusOK, galaxyConfig{Policy: &policy, Servers: s.galaxySummary(),
		ServerURL: get(settingGalaxyURL), TokenSet: get(settingGalaxyToken) != "", CLIArgs: get(settingGalaxyCLIArgs),
	})
}

func (s *Server) handleSetGalaxy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in galaxyConfig
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if in.Policy != nil && !in.Policy.valid() {
		writeErr(w, 400, "Invalid Galaxy policy or project ID")
		return
	}
	in.Servers = nil
	if in.Policy != nil && (in.Policy.Server != "" || len(in.Policy.Sources) > 0) {
		entries, e := profiles()
		if e != nil || in.Policy.Server != "" && (entries[in.Policy.Server].URL == "" || in.Policy.Mode == "") {
			writeErr(w, 400, "Choose a configured profile and managed mode")
			return
		}
		for id, source := range in.Policy.Sources {
			if !galaxyProjectID.MatchString(id) || entries[source].URL == "" || in.Policy.Mode == "" && in.Policy.Projects[id] == "" {
				writeErr(w, 400, "Invalid project profile or mode")
				return
			}
		}
	}
	in.ServerURL = strings.TrimSpace(in.ServerURL)
	if in.Policy != nil && (in.Policy.Mode != "" || len(in.Policy.Projects) > 0) && in.CLIArgs != "" {
		writeErr(w, 400, "Custom CLI arguments require legacy mode")
		return
	}
	if in.ServerURL != "" && (in.Policy != nil && (in.Policy.Mode != "" || len(in.Policy.Projects) > 0) || in.Token != "") {
		u, err := url.Parse(in.ServerURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			writeErr(w, 400, "Use an HTTPS Galaxy API URL without credentials")
			return
		}
	}
	settings := map[string]string{settingGalaxyURL: in.ServerURL, settingGalaxyToken: in.Token, settingGalaxyCLIArgs: in.CLIArgs}
	if in.Policy != nil {
		raw, _ := json.Marshal(in.Policy)
		settings["galaxy.policy"] = string(raw)
	}
	if in.KeepToken {
		if in.Token != "" {
			writeErr(w, 400, "Choose one token option")
			return
		}
		delete(settings, settingGalaxyToken)
	}
	if err := s.store.SaveGalaxySettings(r.Context(), settings); err != nil {
		writeErr(w, 500, "Cannot save Galaxy settings")
		return
	}
	in.TokenSet = in.Token != "" || in.KeepToken
	in.Token = ""
	s.recordActivity(r.Context(), s.actor(r.Context()), "galaxy.settingsUpdated", "", "")
	writeJSON(w, http.StatusOK, in)
}

var galaxyProjectID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func (p galaxyPolicy) valid() bool {
	valid := func(v string) bool { return v == "prefer-cache" || v == "offline" || v == "online" }
	if p.Mode != "" && !valid(p.Mode) {
		return false
	}
	for id, expr := range p.Schedules {
		if _, err := parseCron(expr); (err != nil && expr != "@warm") || !galaxyProjectID.MatchString(id) {
			return false
		}
	}
	for k, v := range p.Projects {
		if !galaxyProjectID.MatchString(k) || !valid(v) {
			return false
		}
	}
	return true
}
func (s *Server) readGalaxyPolicy(ctx context.Context) (p galaxyPolicy, err error) {
	raw, ok, err := s.store.GetSetting(ctx, "galaxy.policy")
	if err == nil && ok && (json.Unmarshal([]byte(raw), &p) != nil || !p.valid()) {
		err = errors.New("invalid Galaxy policy")
	}
	return
}
func (s *Server) configureGalaxy(ctx context.Context, spec *model.ExecSpec, offline bool) error {
	if !spec.GalaxyInstall {
		return nil
	}
	values, err := s.store.GalaxySettings(ctx)
	if err != nil {
		return err
	}
	var p galaxyPolicy
	if raw, ok := values["galaxy.policy"]; ok && (json.Unmarshal([]byte(raw), &p) != nil || !p.valid()) {
		return errors.New("invalid Galaxy settings")
	}
	mode := p.Mode
	if m := p.Projects[spec.ProjectID]; m != "" && mode != "offline" {
		mode = m
	}
	if spec.GalaxyTask != "" && mode == "" {
		return errNotReady("Enable a managed dependency mode first")
	}
	if spec.GalaxyTask == "warm" && mode != "prefer-cache" {
		return errNotReady("Warm-up requires prefer-cache")
	}
	if offline || spec.GalaxyTask != "" && spec.GalaxyTask != "refresh" && spec.GalaxyTask != "warm" {
		mode = "offline"
	}
	if mode == "offline" && spec.RefreshGalaxy {
		return errors.New("offline policy forbids Galaxy refresh")
	}
	if spec.Env == nil {
		spec.Env = map[string]string{}
	}
	for k := range spec.Env {
		if strings.HasPrefix(k, "ANSIBLE_GALAXY_") && (mode != "" || values[settingGalaxyURL] != "") {
			if spec.GalaxyMode == "" && mode != "" {
				return errNotReady("Configure Galaxy sources through administration")
			}
			delete(spec.Env, k)
		}
	}
	source := p.Server
	if override := p.Sources[spec.ProjectID]; override != "" {
		source = override
	}
	if source != "" {
		entries, e := profiles()
		if e != nil || entries[source].URL == "" || mode == "" {
			return invalidProfile
		}
		entries[source].apply(spec.Env)
	} else if endpoint := strings.TrimSpace(values[settingGalaxyURL]); endpoint != "" {
		spec.Env["ANSIBLE_GALAXY_SERVER_LIST"] = "ansible_ui"
		spec.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_URL"] = endpoint
		if token := strings.TrimSpace(values[settingGalaxyToken]); token != "" {
			spec.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_TOKEN"] = token
		}
	}
	spec.GalaxyArgs = strings.Fields(values[settingGalaxyCLIArgs])
	spec.GalaxyMode = mode
	if mode != "" {
		if len(spec.GalaxyArgs) > 0 {
			return errNotReady("Remove legacy Galaxy CLI arguments before enabling managed caching")
		}
		if s.cfg.AppSecret == "" || s.cfg.AppSecret == "change-me-in-production-please" {
			return errNotReady("Configure a private APP_SECRET for managed Galaxy")
		}
		mac := hmac.New(sha256.New, []byte(s.cfg.AppSecret))
		mac.Write([]byte("galaxy-bundle-v1\x00" + spec.ProjectID))
		spec.GalaxyKey = mac.Sum(nil)
	}
	return nil
}

func (s *Server) handleGalaxyTask(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in struct{ ProjectID, Action, RunnerTag string }
	if decodeJSON(r, &in) != nil || !galaxyProjectID.MatchString(in.ProjectID) {
		writeErr(w, 400, "Invalid project")
		return
	}
	switch in.Action {
	case "refresh", "validate", "pin", "unpin", "rollback", "preview", "import":
	default:
		writeErr(w, 400, "Invalid Galaxy action")
		return
	}
	run, e := s.launchGalaxy(r.Context(), in.ProjectID, in.Action, in.RunnerTag, s.actor(r.Context()))
	if e != nil {
		s.launchError(w, e)
		return
	}
	writeJSON(w, 202, map[string]string{"id": run.ID})
}

func (s *Server) launchGalaxy(ctx context.Context, id, action, tag, actor string) (*model.Run, error) {
	r := &model.Run{ProjectID: id, App: model.AppAnsible, Name: "Galaxy " + action, TriggeredBy: actor, GalaxyTask: action, RefreshGalaxy: action == "refresh"}
	err := s.launchRun(ctx, r, "", nil, "", "", "", tag, false)
	if err != nil {
		s.saveEvent(ctx, actor, "galaxy."+action, id, "Request rejected", "failed")
		return nil, err
	}
	s.recordActivity(ctx, actor, "galaxy."+action, id, "Queued run "+r.ID)
	return r, nil
}

// The elected scheduler claims each UTC minute once per project, even
// across leadership changes. No playbook is attached to these jobs.
func (s *Server) galaxySchedules(ctx context.Context, now time.Time) {
	p, err := s.readGalaxyPolicy(ctx)
	if err != nil {
		return
	}
	at := now.Truncate(time.Minute)
	for project, expr := range p.Schedules {
		if p.Mode == "offline" || p.Projects[project] == "offline" {
			continue
		}
		if expr == "@warm" {
			if p.Projects[project] != "prefer-cache" && !(p.Projects[project] == "" && p.Mode == "prefer-cache") {
				continue
			}
			source := p.Server
			if p.Sources[project] != "" {
				source = p.Sources[project]
			}
			if source != "" {
				entries, e := profiles()
				if e != nil || entries[source].URL == "" {
					continue
				}
				if entries[source].Monitor {
					v, ok := s.galaxyReports.Load(source)
					if !ok {
						continue
					}
					report := v.(galaxyReport)
					if !report.Available || report.Count == 0 || report.URL != entries[source].URL || now.Unix()-report.Checked > 900 {
						continue
					}
				}
			}
			s.warmOnce(ctx, project, at)
			continue
		}
		plan, err := parseCron(expr)
		if err != nil || !plan.Next(at.Add(-time.Minute)).Equal(at) {
			continue
		}
		if !s.store.ClaimGalaxyRefresh(ctx, project, at.Format(time.RFC3339)) {
			continue
		}
		_, _ = s.launchGalaxy(ctx, project, "refresh", "", "scheduler")
	}
}

func (s *Server) warmOnce(ctx context.Context, id string, at time.Time) {
	key := "galaxy.warming." + id
	prev, exists, err := s.store.GetSetting(ctx, key)
	if err != nil {
		return
	}
	if exists {
		run, err := s.store.GetRun(ctx, prev)
		if err == nil {
			switch run.Status {
			case "success":
				if s.store.CompleteGalaxyWarmup(ctx, id, prev) {
					s.recordActivity(ctx, "scheduler", "galaxy.warmed", id, prev)
				}
				return
			case "failed", "canceled", "cancelled":
			default:
				return
			}
		}
	}
	if !s.store.ClaimGalaxyRefresh(ctx, id, at.Truncate(15*time.Minute).Format(time.RFC3339)) {
		return
	}
	run, err := s.launchGalaxy(ctx, id, "warm", "", "scheduler")
	if err == nil {
		if err = s.store.SetSetting(ctx, key, run.ID); err != nil {
			s.log.Warn("Cannot track Galaxy warm-up", "project", id)
		}
	}
}
