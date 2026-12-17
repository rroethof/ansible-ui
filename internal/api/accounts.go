package api

import (
	"github.com/rroethof/ansible-ui/internal/store"
	"golang.org/x/crypto/bcrypt"
	"net/http"
	"net/mail"
	"strings"
)

func (s *Server) accountDetails(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	ctx, id := r.Context(), r.PathValue("id")
	if _, err := s.store.GetUser(ctx, id); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	projects, events, err := s.store.AccountHistory(ctx, id)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	tokens, err := s.store.ListTokens(ctx, id, "")
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"projects": projects, "events": events, "tokens": tokens})
}

func (s *Server) editAccount(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	var in store.AccountEdit
	if decodeJSON(r, &in) != nil || in.Revision == nil || (in.Email == nil && in.Role == nil && in.Suspended == nil && !in.Reset) {
		writeErr(w, 400, "Choose an account change and provide the current revision.")
		return
	}
	var changes []string
	if in.Role != nil {
		if *in.Role != "admin" && *in.Role != "user" {
			writeErr(w, 400, "Invalid role")
			return
		}
		changes = append(changes, "role="+*in.Role)
	}
	if in.Email != nil {
		*in.Email = strings.TrimSpace(*in.Email)
		if *in.Email != "" {
			a, err := mail.ParseAddress(*in.Email)
			if err != nil || a.Address != *in.Email {
				writeErr(w, 400, "Invalid email")
				return
			}
		}
		changes = append(changes, "email changed")
	}
	if in.Suspended != nil {
		if *in.Suspended {
			changes = append(changes, "suspended")
		} else {
			changes = append(changes, "reactivated")
		}
	}
	if in.Reset {
		changes = append(changes, "password change required")
	}
	ctx, id := r.Context(), r.PathValue("id")
	target, err := s.store.GetUser(ctx, id)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	actor := currentUser(r)
	if err = s.store.EditAccount(ctx, actor.ID, id, in); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(ctx, actor.Username, "user.updated", target.Username, strings.Join(changes, ", "))
	w.WriteHeader(204)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, Next string }
	u := currentUser(r)
	c, err := r.Cookie(sessionCookie)
	if err != nil || !u.MustChange {
		writeErr(w, 403, "No password change pending")
		return
	}
	if decodeJSON(r, &in) != nil || len(in.Next) < 12 || len(in.Next) > 72 || in.Current == in.Next {
		writeErr(w, 400, "Choose a different password of 12 to 72 bytes.")
		return
	}
	_, old, err := s.store.GetUserByUsername(r.Context(), u.Username)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(old), []byte(in.Current)) != nil {
		writeErr(w, 400, "Incorrect current password.")
		return
	}
	next, err := bcrypt.GenerateFromPassword([]byte(in.Next), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, 400, "Invalid password")
		return
	}
	if err = s.store.ChangeRequiredPassword(r.Context(), u.ID, old, string(next), c.Value); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), u.Username, "user.passwordChanged", u.Username, "")
	s.loginCookie(w, r, sessionCookie, "", -1)
	s.loginCookie(w, r, trustCookie, "", -1)
	w.WriteHeader(204)
}
