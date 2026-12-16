package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strconv"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
	"github.com/rroethof/ansible-ui/internal/store"
)

const challengeCookie = "aui_challenge"
const trustCookie = "aui_trusted"
const trustLifetime = 30 * 24 * time.Hour

func (s *Server) require2FA(ctx context.Context) bool {
	v, ok, err := s.store.GetSetting(ctx, store.Require2FA)
	return err != nil || !ok || v != "false"
}

func (s *Server) factorPolicy(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	if r.Method == "PUT" {
		var in struct{ Required *bool }
		if decodeJSON(r, &in) != nil || in.Required == nil {
			writeErr(w, 400, "required must be a boolean")
			return
		}
		if err := s.store.SetSetting(r.Context(), store.Require2FA, boolStr(*in.Required)); err != nil {
			s.handleStoreErr(w, err)
			return
		}
		s.recordActivity(r.Context(), currentUser(r).Username, "auth.2faPolicy", "require2fa", boolStr(*in.Required))
	}
	writeJSON(w, 200, map[string]bool{"required": s.require2FA(r.Context())})
}

func loginToken() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
func cookieHash(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil || len(c.Value) != 64 {
		return ""
	}
	return hashToken(c.Value)
}

func (s *Server) loginCookie(w http.ResponseWriter, r *http.Request, name, value string, ttl time.Duration) {
	cookie := http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: s.cfg.CookieSecure || r.TLS != nil, SameSite: http.SameSiteLaxMode, Expires: time.Now().Add(ttl)}
	if ttl < 0 {
		cookie.MaxAge = -1
	}
	http.SetCookie(w, &cookie)
}

func (s *Server) finishLogin(w http.ResponseWriter, r *http.Request, c store.Challenge, hash string, remember bool, step int64) bool {
	token := loginToken()
	var trust, trustHash string
	if remember && hash != "" {
		trust = loginToken()
		trustHash = hashToken(trust)
	}
	if hash == "" && c.Kind != "password" {
		trustHash = cookieHash(r, trustCookie)
	}
	device, peer := loginDevice(r)
	policy := s.policy(r.Context())
	ttl := time.Duration(policy.SessionHours) * time.Hour
	if err := s.store.CompleteLogin(r.Context(), c, hash, token, trustHash, device, peer, policy.TrustDays, time.Now().Add(ttl), step); err != nil {
		writeErr(w, 401, "Login expired or code already used. Try a new code.")
		return false
	}
	s.loginCookie(w, r, challengeCookie, "", -1)
	s.loginCookie(w, r, sessionCookie, token, ttl)
	if trust != "" {
		s.loginCookie(w, r, trustCookie, trust, time.Duration(policy.TrustDays)*24*time.Hour)
	}
	return true
}

// All interactive providers, including LDAP and SSO, enter this gate.
func (s *Server) beginLogin(w http.ResponseWriter, r *http.Request, u *model.User, provider string, redirect bool) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	c, trusted, err := s.store.FactorState(ctx, u.ID, cookieHash(r, trustCookie))
	if errors.Is(err, pgx.ErrNoRows) {
		writeErr(w, 401, "Invalid credentials or inactive account")
		return
	}
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	c.Provider = provider
	if c.Kind == "setup" && !s.require2FA(ctx) {
		c.Kind = "password"
	}
	if c.Kind == "password" || (c.Kind != "setup" && trusted) {
		if !s.finishLogin(w, r, c, "", false, 0) {
			return
		}
		s.recordActivity(ctx, u.Username, "auth.login", u.Username, provider)
		if redirect {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		status := 200
		if provider == "setup" {
			status = 201
		}
		writeJSON(w, status, u)
		return
	}
	if c.Kind == "setup" {
		c.Secret, err = s.cipher.Encrypt([]byte(generateTOTPSecret()))
		if err != nil {
			writeErr(w, 500, "cannot prepare authenticator")
			return
		}
	}
	if c.Kind == "email" {
		code := newOTPCode()
		c.Secret = []byte(hashOTP(code))
		if err = s.sendOTPEmail(ctx, u.Email, code); err != nil {
			writeErr(w, 502, "could not send the login code email")
			return
		}
	}
	token := loginToken()
	if err = s.store.StartChallenge(ctx, hashToken(token), c); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.loginCookie(w, r, challengeCookie, token, 10*time.Minute)
	s.loginCookie(w, r, sessionCookie, "", -1)
	if redirect {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	writeJSON(w, 200, map[string]any{"twoFactorRequired": true, "method": c.Kind})
}

func (s *Server) pendingFactor(r *http.Request) map[string]string {
	hash := cookieHash(r, challengeCookie)
	if hash == "" {
		return nil
	}
	c, err := s.store.Challenge(r.Context(), hash, false)
	if err != nil {
		return nil
	}
	out := map[string]string{"method": c.Kind, "trustDays": strconv.Itoa(s.policy(r.Context()).TrustDays)}
	if c.Kind == "recovery" {
		out["method"] = "setup"
	}
	if c.Kind == "setup" || c.Kind == "recovery" {
		u, err := s.store.GetUser(r.Context(), c.UserID)
		if err != nil {
			return nil
		}
		secret, err := s.cipher.Decrypt(c.Secret)
		if err != nil {
			return nil
		}
		out["secret"] = string(secret)
		out["qrDataUri"] = qrDataURI(otpauthURL(string(secret), u.Username))
	}
	return out
}

func (s *Server) verifyLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var in struct {
		Code             string
		Remember, Cancel bool
	}
	if decodeJSON(r, &in) != nil {
		writeErr(w, 400, "invalid request")
		return
	}
	hash := cookieHash(r, challengeCookie)
	if in.Cancel {
		if err := s.store.CancelChallenge(r.Context(), hash); err != nil {
			s.handleStoreErr(w, err)
			return
		}
		s.loginCookie(w, r, challengeCookie, "", -1)
		w.WriteHeader(204)
		return
	}
	c, err := s.store.Challenge(r.Context(), hash, true)
	if err != nil {
		writeErr(w, 401, "Verification expired. Sign in again.")
		return
	}
	if user, e := s.store.GetUser(r.Context(), c.UserID); e == nil {
		setAuditActor(r, user.Username)
	}
	if !s.allowAttempt(w, r, "factor:"+c.UserID) {
		return
	}
	if c.Kind == "totp" && len(in.Code) > 6 {
		s.recoverFactor(w, r, c, hash, in.Code)
		return
	}
	step := int64(-1)
	valid := false
	switch c.Kind {
	case "email":
		valid = hmac.Equal(c.Secret, []byte(hashOTP(in.Code)))
	case "totp", "setup", "recovery":
		blob := c.Secret
		if c.Kind == "totp" {
			var enabled bool
			blob, enabled, err = s.store.GetUserTOTP(r.Context(), c.UserID)
			if err != nil || !enabled {
				writeErr(w, 401, "Sign in again.")
				return
			}
		}
		secret, err := s.cipher.Decrypt(blob)
		if err == nil {
			step, valid = matchingStep(string(secret), in.Code)
		}
	}
	if !valid {
		writeErr(w, 401, "Incorrect verification code.")
		return
	}
	if !s.finishLogin(w, r, c, hash, in.Remember, step) {
		return
	}
	s.store.ClearAttempts(r.Context(), hashToken("factor:"+c.UserID))
	u, err := s.store.GetUser(r.Context(), c.UserID)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if c.Kind == "setup" || c.Kind == "recovery" {
		s.recordActivity(r.Context(), u.Username, "auth.2faEnabled", u.Username, "")
	}
	s.recordActivity(r.Context(), u.Username, "auth.login", u.Username, c.Provider)
	writeJSON(w, 200, u)
}
