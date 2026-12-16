package api

import "net/http"

func (s *Server) changeAuthenticator(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	u := currentUser(r)
	session := cookieHash(r, sessionCookie)
	if session == "" || !u.TwoFactorEnabled {
		writeErr(w, 403, "Sign in with an enrolled account.")
		return
	}
	var in struct{ Action, Code string }
	if decodeJSON(r, &in) != nil {
		writeErr(w, 400, "Invalid request.")
		return
	}
	if in.Action == "cancel" {
		if err := s.store.CancelFactorChange(ctx, u.ID, session); err != nil {
			s.handleStoreErr(w, err)
			return
		}
		w.WriteHeader(204)
		return
	}
	if in.Action != "start" && in.Action != "confirm" {
		writeErr(w, 400, "Unknown action.")
		return
	}
	allowed, err := s.store.FactorChangeAttempt(ctx, u.ID)
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if !allowed {
		writeErr(w, 429, "Too many attempts. Try again in ten minutes.")
		return
	}
	var blob []byte
	if in.Action == "start" {
		blob, _, err = s.store.GetUserTOTP(ctx, u.ID)
	} else {
		blob, err = s.store.PendingFactor(ctx, u.ID, session)
	}
	if err != nil || len(blob) == 0 {
		writeErr(w, 409, "Change unavailable or expired. Start again.")
		return
	}
	key, err := s.cipher.Decrypt(blob)
	if err != nil {
		writeErr(w, 500, "Cannot read authenticator.")
		return
	}
	step, valid := matchingStep(string(key), in.Code)
	if !valid {
		writeErr(w, 400, "Incorrect code. Please try again.")
		return
	}
	var secret string
	var ok bool
	if in.Action == "start" {
		secret = generateTOTPSecret()
		next, e := s.cipher.Encrypt([]byte(secret))
		if e != nil {
			writeErr(w, 500, "Cannot prepare authenticator.")
			return
		}
		ok, err = s.store.BeginFactorChange(ctx, u.ID, session, blob, next, step)
	} else {
		ok, err = s.store.FinishFactorChange(ctx, u.ID, session, blob, step)
	}
	if err != nil {
		s.handleStoreErr(w, err)
		return
	}
	if !ok {
		writeErr(w, 409, "Code already used or change expired. Use a fresh code.")
		return
	}
	if in.Action == "start" {
		uri := otpauthURL(secret, u.Username)
		writeJSON(w, 200, map[string]string{"secret": secret, "otpauthUrl": uri, "qrDataUri": qrDataURI(uri)})
		return
	}
	s.loginCookie(w, r, trustCookie, "", -1)
	s.loginCookie(w, r, sessionCookie, "", -1)
	s.recordActivity(ctx, u.Username, "auth.authenticatorChanged", u.Username, "")
	w.WriteHeader(204)
}
