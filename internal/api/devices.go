package api

import (
	"net"
	"net/http"
	"strings"
)

// Use the direct peer only. Forwarded headers need a configured proxy trust boundary.
func loginDevice(r *http.Request) (string, string) {
	ua := r.UserAgent()
	browser, os := "Other browser", "Other OS"
	for _, pair := range [][2]string{{"Edg/", "Edge"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"}, {"OPR/", "Opera"}, {"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"}} {
		if strings.Contains(ua, pair[0]) {
			browser = pair[1]
			break
		}
	}
	for _, pair := range [][2]string{{"Android", "Android"}, {"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Windows", "Windows"}, {"Macintosh", "macOS"}, {"Linux", "Linux"}} {
		if strings.Contains(ua, pair[0]) {
			os = pair[1]
			break
		}
	}
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	return browser + " · " + os, peer
}

func (s *Server) listDevices(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		writeErr(w, 401, "Sign in again")
		return
	}
	devices, err := s.store.Devices(r.Context(), currentUser(r).ID, cookie.Value, cookieHash(r, trustCookie))
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	writeJSON(w, 200, devices)
}

func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	if err := s.store.RevokeSession(r.Context(), u.ID, r.PathValue("session")); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	s.recordActivity(r.Context(), u.Username, "auth.sessionRevoked", u.Username, "")
	w.WriteHeader(204)
}

func (s *Server) revokeBrowser(w http.ResponseWriter, r *http.Request) {
	actor := currentUser(r)
	target := actor
	if id := r.PathValue("id"); id != "" {
		if !s.requireAdmin(w, r) {
			return
		}
		u, err := s.store.GetUser(r.Context(), id)
		if err != nil {
			s.handleStoreErr(w, err)
			return
		}
		target = u
	}
	browser := r.PathValue("browser")
	if err := s.store.RevokeBrowsers(r.Context(), target.ID, browser); err != nil {
		s.handleStoreErr(w, err)
		return
	}
	detail := "one browser"
	if browser == "" {
		detail = "all browsers"
		if actor.ID == target.ID {
			s.loginCookie(w, r, trustCookie, "", -1)
		}
	}
	s.recordActivity(r.Context(), actor.Username, "auth.trustRevoked", target.Username, detail)
	w.WriteHeader(204)
}
