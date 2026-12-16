package api

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestFactorStep(t *testing.T) {
	secret := generateTOTPSecret()
	step := time.Now().Unix() / 30
	if got, ok := matchingStep(secret, totpAt(secret, uint64(step))); !ok || got != step {
		t.Fatal("wrong step")
	}
	if _, ok := matchingStep(secret, ""); ok {
		t.Fatal("empty code accepted")
	}
}

func TestBrowserTrustCookie(t *testing.T) {
	r := httptest.NewRequest("POST", "https://example.org/api/auth/verify", nil)
	w := httptest.NewRecorder()
	token := loginToken()
	new(Server).loginCookie(w, r, trustCookie, token, trustLifetime)
	c := w.Result().Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.Expires.Before(time.Now().Add(720*time.Hour-2*time.Second)) || c.Expires.After(time.Now().Add(720*time.Hour)) {
		t.Fatal("invalid trust cookie")
	}
	r.AddCookie(c)
	if cookieHash(r, trustCookie) != hashToken(token) {
		t.Fatal("invalid cookie hash")
	}
}
