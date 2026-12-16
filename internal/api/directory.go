package api

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-ldap/ldap/v3"
	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

type directoryRow struct {
	store.DirectoryUser
	Matches   []string    `json:"matches"`
	Proposed  string      `json:"proposed"`
	Effective store.Grant `json:"effective"`
	Conflict  bool        `json:"conflict"`
}

func previewDirectory(users []store.DirectoryUser, rules []store.DirectoryRule, visibility string, lookup func(string) ([]string, error)) ([]directoryRow, error) {
	rows := []directoryRow{}
	for _, u := range users {
		var groups []string
		if len(rules) > 0 {
			var err error
			groups, err = lookup(u.Username)
			if err != nil {
				return nil, err
			}
		}
		role, matches := store.MatchGroups(rules, groups)
		rows = append(rows, directoryRow{DirectoryUser: u, Matches: matches, Proposed: role, Effective: store.ResolveGrant(u.Admin, visibility, u.Local, role, u.Custom), Conflict: len(matches) > 1 || role != "" && (u.Admin || u.Local != "")})
	}
	return rows, nil
}

func (s *Server) directoryPreview(ctx context.Context, p *model.Project, users []store.DirectoryUser, rules []store.DirectoryRule) ([]directoryRow, error) {
	if len(rules) == 0 || len(users) == 0 {
		return previewDirectory(users, rules, p.Visibility, nil)
	}
	cfg := s.cfg.LDAP
	if !cfg.Enabled || cfg.URL == "" || cfg.UserBaseDN == "" {
		return nil, errLDAPUnavailable
	}
	conn, err := ldap.DialURL(cfg.URL, ldap.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetTimeout(5 * time.Second)
	if cfg.StartTLS {
		if err = conn.StartTLS(&tls.Config{ServerName: hostOnly(cfg.URL), MinVersion: tls.VersionTLS12}); err != nil {
			return nil, err
		}
	}
	if cfg.BindDN != "" {
		if err = conn.Bind(cfg.BindDN, cfg.BindPassword); err != nil {
			return nil, err
		}
	}
	attr := s.ldapGroupAttr(ctx)
	deadline := time.Now().Add(25 * time.Second)
	return previewDirectory(users, rules, p.Visibility, func(username string) ([]string, error) {
		if ctx.Err() != nil || time.Now().After(deadline) {
			return nil, errLDAPUnavailable
		}
		filter := fmt.Sprintf(cfg.UserFilter, ldap.EscapeFilter(username))
		res, err := conn.Search(ldap.NewSearchRequest(cfg.UserBaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 5, false, filter, []string{attr}, nil))
		if err != nil || len(res.Entries) > 1 || len(res.Referrals) > 0 {
			return nil, errLDAPUnavailable
		}
		if len(res.Entries) == 0 {
			return nil, nil
		}
		return res.Entries[0].GetEqualFoldAttributeValues(attr), nil
	})
}

func (s *Server) directory(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx, id := r.Context(), r.PathValue("id")
	p, err := s.store.GetProject(ctx, id)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	prev, users, err := s.store.DirectoryState(ctx, id)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if r.Method == "GET" {
		writeJSON(w, 200, map[string]any{"enabled": s.cfg.LDAP.Enabled, "rules": prev, "users": users})
		return
	}
	var in struct {
		Rules []store.DirectoryRule `json:"rules"`
		Apply string                `json:"apply"`
	}
	if decodeJSON(r, &in) != nil || in.Rules == nil || len(in.Rules) > 100 {
		writeErr(w, 400, "Invalid directory rules")
		return
	}
	for i, rule := range in.Rules {
		name := strings.TrimSpace(rule.Group)
		if name == "" || len(name) > 1024 || !slices.Contains([]string{"viewer", "editor", "admin"}, rule.Role) {
			writeErr(w, 400, "Choose an exact group and a project role")
			return
		}
		for _, before := range in.Rules[:i] {
			if strings.EqualFold(name, before.Group) {
				writeErr(w, 400, "Duplicate LDAP group")
				return
			}
		}
		in.Rules[i].Group = name
	}
	rows, err := s.directoryPreview(ctx, p, users, in.Rules)
	if err != nil {
		writeErr(w, 503, "Directory lookup incomplete. No grants changed.")
		return
	}
	raw, _ := json.Marshal([]any{id, p.Visibility, prev, in.Rules, rows})
	digest := hashToken(string(raw))
	if in.Apply != "" {
		if in.Apply != digest {
			writeErr(w, 409, "Access changed. Preview again.")
			return
		}
		grants := map[string]string{}
		for _, row := range rows {
			grants[row.ID] = row.Proposed
		}
		if err = s.store.ReplaceDirectory(ctx, id, prev, in.Rules, grants); err != nil {
			writeErr(w, 409, "Unable to apply access. Preview again.")
			return
		}
		s.recordActivity(ctx, "", "member.directorySync", id, "")
	}
	writeJSON(w, 200, map[string]any{"rows": rows, "digest": digest})
}
