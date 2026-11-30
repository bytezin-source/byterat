package main

import (
	"net/http/httptest"
	"testing"
)

func TestOriginAllowed(t *testing.T) {
	req := httptest.NewRequest("POST", "http://panel.example/api/config", nil)
	req.Host = "panel.example"

	cases := []struct {
		name   string
		origin string
		xfh    string
		extra  []string
		want   bool
	}{
		{"empty", "", "", nil, true},
		{"same host", "http://panel.example", "", nil, true},
		{"other host", "https://evil.example", "", nil, false},
		{"localhost", "http://localhost:8080", "", nil, true},
		{"configured public url", "https://public.example", "", []string{"https://public.example"}, true},
		{"proxy forwarded host", "https://public.example", "public.example, proxy.local", nil, true},
		{"proxy port is ignored", "https://public.example", "public.example:8443", nil, true},
		{"userinfo cannot fake host", "https://panel.example@evil.example", "", nil, false},
	}
	for _, c := range cases {
		req.Header.Set("Origin", c.origin)
		if c.xfh != "" {
			req.Header.Set("X-Forwarded-Host", c.xfh)
		} else {
			req.Header.Del("X-Forwarded-Host")
		}
		if got := originAllowed(req, c.origin, c.extra); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
