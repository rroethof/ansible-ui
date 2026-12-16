package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

const (
	settingSyslogEnabled  = "syslog.enabled"
	settingSyslogAddress  = "syslog.address"  // host:port
	settingSyslogProtocol = "syslog.protocol" // udp | tcp
	settingSyslogTag      = "syslog.tag"      // APP-NAME field
	settingLogHTTPEnabled = "logexport.http_enabled"
	settingLogHTTPURL     = "logexport.http_url"    // e.g. a Splunk HEC / Elasticsearch _doc URL
	settingLogHTTPToken   = "logexport.http_token"  // auth token (format-dependent)
	settingLogHTTPFormat  = "logexport.http_format" // splunk | elasticsearch | generic
)

const syslogFacility = 16 // local0

// forwardSyslog ships a run-completion event to an external syslog collector
// (RFC 5424) when enabled — the "log export to external systems" capability.
func (s *Server) forwardSyslog(run *model.Run, status string) {
	ctx := context.Background()
	if !s.boolSetting(ctx, settingSyslogEnabled) {
		return
	}
	addr, _, _ := s.store.GetSetting(ctx, settingSyslogAddress)
	addr = strings.TrimSpace(addr)
	if !allowedSyslog(addr) {
		s.deliveryFailed()
		return
	}
	proto, _, _ := s.store.GetSetting(ctx, settingSyslogProtocol)
	if proto != "tcp" {
		proto = "udp"
	}
	tag, _, _ := s.store.GetSetting(ctx, settingSyslogTag)
	if strings.TrimSpace(tag) == "" {
		tag = "ansible-ui"
	}

	severity := 5 // notice
	switch status {
	case model.StatusSuccess:
		severity = 6 // info
	case model.StatusFailed, model.StatusCanceled:
		severity = 3 // error
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "ansible-ui"
	}
	exit := ""
	if run.ExitCode != nil {
		exit = strconv.Itoa(*run.ExitCode)
	}
	by := run.TriggeredBy
	if by == "" {
		by = "system"
	}
	msg := fmt.Sprintf("run=%q status=%s project=%q app=%s exit=%s by=%s id=%s",
		run.Name, status, run.ProjectName, run.App, exit, by, run.ID)
	// RFC 5424: <PRI>1 TIMESTAMP HOST APP PROCID MSGID SD MSG
	line := fmt.Sprintf("<%d>1 %s %s %s %s RUN - %s",
		syslogFacility*8+severity, time.Now().Format(time.RFC3339), host, tag, run.ID, msg)

	conn, err := net.DialTimeout(proto, addr, 5*time.Second)
	if err != nil {
		s.deliveryFailed()
		s.log.Warn("syslog forward failed", "addr", addr, "err", err)
		return
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if proto == "tcp" {
		line += "\n"
	}
	if _, err := conn.Write([]byte(line)); err != nil {
		s.deliveryFailed()
		s.log.Warn("syslog write failed", "addr", addr, "err", err)
	} else {
		s.monitor.syslog.Store(time.Now().Unix())
	}
}

// forwardHTTPLog posts a run-completion event as JSON to an HTTP collector
// (Splunk HEC shape: {event, sourcetype, time}); auth via "Authorization: Splunk
// <token>" when a token is set. Generic collectors accept the same body.
func (s *Server) forwardHTTPLog(run *model.Run, status string) {
	ctx := context.Background()
	if !s.boolSetting(ctx, settingLogHTTPEnabled) {
		return
	}
	url, _, _ := s.store.GetSetting(ctx, settingLogHTTPURL)
	url = strings.TrimSpace(url)
	if !allowedLogURL(url) {
		s.deliveryFailed()
		return
	}
	exit := 0
	if run.ExitCode != nil {
		exit = *run.ExitCode
	}
	by := run.TriggeredBy
	if by == "" {
		by = "system"
	}
	event := map[string]any{
		"id": run.ID, "run": run.Name, "status": status, "project": run.ProjectName,
		"app": run.App, "playbook": run.Playbook, "exitCode": exit, "by": by, "time": time.Now().Format(time.RFC3339),
	}
	format, _, _ := s.store.GetSetting(ctx, settingLogHTTPFormat)
	tok := strings.TrimSpace(func() string { v, _, _ := s.store.GetSetting(ctx, settingLogHTTPToken); return v }())

	var body []byte
	authHeader := ""
	switch format {
	case "elasticsearch", "generic":
		// Post the flat event document; the token (if any) is used verbatim as the
		// Authorization header (e.g. "ApiKey …" / "Bearer …" / "Basic …").
		body, _ = json.Marshal(event)
		authHeader = tok
	default: // splunk HEC
		body, _ = json.Marshal(map[string]any{"event": event, "sourcetype": "ansible-ui", "time": time.Now().Unix()})
		if tok != "" {
			authHeader = "Splunk " + tok
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		s.deliveryFailed()
		return
	}
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		s.deliveryFailed()
	}
}

func allowedLogURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && slices.Contains(strings.Split(os.Getenv("LOG_HTTP_DESTINATIONS"), ","), raw)
}

type syslogConfig struct {
	Enabled     bool   `json:"enabled"`
	Address     string `json:"address"`
	Protocol    string `json:"protocol"`
	Tag         string `json:"tag"`
	HTTPEnabled bool   `json:"httpEnabled"`
	HTTPURL     string `json:"httpUrl"`
	HTTPToken   string `json:"httpToken"`
	HTTPFormat  string `json:"httpFormat"` // splunk | elasticsearch | generic
}

func (s *Server) handleGetSyslog(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	addr, _, _ := s.store.GetSetting(r.Context(), settingSyslogAddress)
	proto, _, _ := s.store.GetSetting(r.Context(), settingSyslogProtocol)
	if proto == "" {
		proto = "udp"
	}
	tag, _, _ := s.store.GetSetting(r.Context(), settingSyslogTag)
	if tag == "" {
		tag = "ansible-ui"
	}
	httpURL, _, _ := s.store.GetSetting(r.Context(), settingLogHTTPURL)
	if !allowedLogURL(httpURL) {
		httpURL = ""
	}
	httpFmt, _, _ := s.store.GetSetting(r.Context(), settingLogHTTPFormat)
	if httpFmt == "" {
		httpFmt = "splunk"
	}
	writeJSON(w, http.StatusOK, syslogConfig{
		Enabled: s.boolSetting(r.Context(), settingSyslogEnabled), Address: addr, Protocol: proto, Tag: tag,
		HTTPEnabled: s.boolSetting(r.Context(), settingLogHTTPEnabled), HTTPURL: httpURL, HTTPFormat: httpFmt,
	})
}

func (s *Server) handleSetSyslog(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in syslogConfig
	if err := decodeJSON(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	if in.Protocol != "tcp" {
		in.Protocol = "udp"
	}
	if strings.TrimSpace(in.Tag) == "" {
		in.Tag = "ansible-ui"
	}
	in.Address = strings.TrimSpace(in.Address)
	in.HTTPURL = strings.TrimSpace(in.HTTPURL)
	if in.Enabled && !allowedSyslog(in.Address) {
		writeErr(w, 400, "Allow host:port in SYSLOG_DESTINATIONS first")
		return
	}
	if in.HTTPEnabled && !allowedLogURL(in.HTTPURL) {
		writeErr(w, 400, "Allow the exact HTTPS URL in LOG_HTTP_DESTINATIONS first")
		return
	}
	if len(in.Tag) > 48 || strings.ContainsAny(in.Tag, " \r\n\t") {
		writeErr(w, 400, "Invalid syslog tag")
		return
	}
	if in.HTTPFormat == "" {
		in.HTTPFormat = "splunk"
	}
	values := map[string]string{settingSyslogEnabled: boolStr(in.Enabled), settingSyslogAddress: in.Address, settingSyslogProtocol: in.Protocol, settingSyslogTag: in.Tag, settingLogHTTPEnabled: boolStr(in.HTTPEnabled), settingLogHTTPURL: in.HTTPURL, settingLogHTTPFormat: in.HTTPFormat}
	old, _, err := s.store.GetSetting(r.Context(), settingLogHTTPURL)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if old != in.HTTPURL || in.HTTPToken != "" || !in.HTTPEnabled {
		values[settingLogHTTPToken] = strings.TrimSpace(in.HTTPToken)
	}
	if err = s.store.SaveSettings(r.Context(), values); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	in.HTTPToken = ""
	s.recordActivity(r.Context(), s.actor(r.Context()), "syslog.updated",
		fmt.Sprintf("syslog=%v http=%v", in.Enabled, in.HTTPEnabled), "")
	writeJSON(w, http.StatusOK, in)
}
