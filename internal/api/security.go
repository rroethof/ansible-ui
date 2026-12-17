package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/rroethof/ansible-ui/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type loginPolicy struct {
	SessionHours int `json:"sessionHours"`
	TrustDays    int `json:"trustDays"`
	Attempts     int `json:"attempts"`
}

func (p loginPolicy) valid() bool {
	return p.SessionHours >= 1 && p.SessionHours <= 720 && p.TrustDays >= 1 && p.TrustDays <= 30 && p.Attempts >= 3 && p.Attempts <= 30
}

func (s *Server) policy(ctx context.Context) loginPolicy {
	var p loginPolicy
	if raw, ok, err := s.store.GetSetting(ctx, "security.policy"); err == nil && ok && json.Unmarshal([]byte(raw), &p) == nil && p.valid() {
		return p
	}
	return loginPolicy{s.cfg.SessionTTL, 30, 10}
}
func (s *Server) securityOverview(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	data, err := s.store.SecurityFindings(r.Context())
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"findings": json.RawMessage(data), "policy": s.policy(r.Context())})
}
func (s *Server) securityPolicy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var p loginPolicy
	if decodeJSON(r, &p) != nil || !p.valid() {
		writeErr(w, 400, "Invalid security limits")
		return
	}
	raw, _ := json.Marshal(p)
	if err := s.store.SetSetting(r.Context(), "security.policy", string(raw)); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), "", "settings.security", "sign-in policy", string(raw))
	w.WriteHeader(204)
}
func (s *Server) allowAttempt(w http.ResponseWriter, r *http.Request, key string) bool {
	allowed, err := s.store.AllowAttempt(r.Context(), hashToken(key), s.policy(r.Context()).Attempts)
	if err != nil {
		s.handleStoreErr(w, err)
		return false
	}
	if !allowed {
		writeErr(w, 429, "Too many attempts. Try again in ten minutes.")
		return false
	}
	return true
}

func sensitive(method, path string) bool {
	if method == "GET" || method == "HEAD" || method == "OPTIONS" {
		return false
	}
	return path == "/api/services" || strings.HasPrefix(path, "/api/services/") || path == "/api/users" || strings.HasPrefix(path, "/api/users/") || strings.HasPrefix(path, "/api/settings/") ||
		path == "/api/tokens" || strings.HasPrefix(path, "/api/tokens/") || path == "/api/roles" || strings.HasPrefix(path, "/api/roles/") ||
		(strings.HasPrefix(path, "/api/projects/") && strings.Contains(path, "/members")) ||
		path == "/api/auth/2fa/recovery" || path == "/api/auth/2fa/email/disable" || path == "/api/auth/2fa/email/enable"
}

func (s *Server) confirmAction(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string
		Send bool
	}
	if decodeJSON(r, &in) != nil {
		writeErr(w, 400, "Invalid request")
		return
	}
	u := currentUser(r)
	ctx := r.Context()
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		writeErr(w, 401, "Sign in again")
		return
	}
	key := "confirm:" + u.ID
	if !s.allowAttempt(w, r, key) {
		return
	}
	step := int64(-1)
	ok := false
	switch {
	case u.TwoFactorEnabled:
		blob, enabled, e := s.store.GetUserTOTP(ctx, u.ID)
		if e == nil && enabled {
			if secret, e := s.cipher.Decrypt(blob); e == nil {
				step, ok = matchingStep(string(secret), in.Code)
			}
		}
	case u.EmailOTPEnabled:
		if in.Send {
			code := newOTPCode()
			if s.store.SetEmailOTP(ctx, u.ID, hashOTP(cookie.Value+code), time.Now().Add(5*time.Minute)) != nil || s.sendOTPEmail(ctx, u.Email, code) != nil {
				writeErr(w, 503, "Unable to send email")
				return
			}
			w.WriteHeader(204)
			return
		}
		ok, _ = s.store.ConsumeEmailOTP(ctx, u.ID, hashOTP(cookie.Value+in.Code))
	default:
		_, hash, e := s.store.GetUserByUsername(ctx, u.Username)
		ok = e == nil && bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Code)) == nil
	}
	if !ok || s.store.ConfirmSession(ctx, u.ID, cookie.Value, step) != nil {
		writeErr(w, 400, "Verification failed. Use a fresh code or sign in again.")
		return
	}
	s.store.ClearAttempts(ctx, hashToken(key))
	s.recordActivity(ctx, "", "auth.confirmed", u.Username, "")
	w.WriteHeader(204)
}

func (s *Server) recoveryCodes(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	u := currentUser(r)
	if !u.TwoFactorEnabled {
		writeErr(w, 409, "Set up an authenticator first.")
		return
	}
	ctx := r.Context()
	if r.Method == "GET" {
		n, err := s.store.RemainingCodes(ctx, u.ID)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]int{"remaining": n})
		return
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		writeErr(w, 401, "Sign in again")
		return
	}
	action := "auth.recoveryRevoked"
	codes, digests := []string{}, []string{}
	if r.Method == "POST" {
		action = "auth.recoveryGenerated"
		for range 8 {
			code := loginToken()[:32]
			codes = append(codes, code)
			digests = append(digests, hashToken(code))
		}
	}
	if err := s.store.ReplaceCodes(ctx, u.ID, c.Value, digests); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(ctx, "", action, u.Username, "")
	writeJSON(w, 200, map[string]any{"codes": codes})
}

func (s *Server) recoverFactor(w http.ResponseWriter, r *http.Request, c store.Challenge, hash, code string) {
	secret, err := s.cipher.Encrypt([]byte(generateTOTPSecret()))
	if err != nil {
		writeErr(w, 500, "Cannot prepare authenticator")
		return
	}
	next := loginToken()
	err = s.store.Recover(r.Context(), c, hash, hashToken(next), hashToken(strings.TrimSpace(code)), secret)
	if err != nil {
		writeErr(w, 400, "Invalid or expired recovery code")
		return
	}
	s.store.ClearAttempts(r.Context(), hashToken("factor:"+c.UserID))
	s.loginCookie(w, r, challengeCookie, next, 10*time.Minute)
	s.recordActivity(r.Context(), "", "auth.recoveryUsed", "authenticator", "")
	writeJSON(w, 200, map[string]bool{"twoFactorRequired": true})
}
