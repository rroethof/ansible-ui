package api

import (
	"net/http/httptest"
	"testing"
)

func TestLoginDevice(t *testing.T) {
	for agent, want := range map[string]string{
		"Chrome/111 Safari/537 Edg/111 Windows": "Edge · Windows",
		"Linux Android Chrome/121":              "Chrome · Android",
		"iPhone FxiOS/1 Safari/500":             "Firefox · iPhone",
		"private agent":                         "Other browser · Other OS",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "[2001:db8::1]:42"
		r.Header.Set("X-Forwarded-For", "192.0.2.1")
		r.Header.Set("User-Agent", agent)
		device, peer := loginDevice(r)
		if device != want || peer != "2001:db8::1" {
			t.Errorf("got %q and %q, want %q and direct peer", device, peer, want)
		}
	}
}
