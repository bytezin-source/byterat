package main

import (
	"net/http/httptest"
	"testing"
)

func TestExtractClientIP(t *testing.T) {
	cases := []struct {
		name   string
		peer   string
		xff    string
		realIP string
		want   string
	}{
		{"public peer ignores headers", "203.0.113.9:5555", "1.1.1.1", "2.2.2.2", "203.0.113.9"},
		{"loopback proxy trusts xff", "127.0.0.1:5555", "1.1.1.1", "", "1.1.1.1"},
		{"private proxy trusts xff", "10.0.0.2:5555", "1.1.1.1", "", "1.1.1.1"},
		{"rightmost xff wins over client-supplied", "127.0.0.1:5555", "6.6.6.6, 7.7.7.7", "", "7.7.7.7"},
		{"x-real-ip wins", "127.0.0.1:5555", "1.1.1.1", "8.8.8.8", "8.8.8.8"},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "http://panel/api/upload", nil)
		req.RemoteAddr = c.peer
		if c.xff != "" {
			req.Header.Set("X-Forwarded-For", c.xff)
		}
		if c.realIP != "" {
			req.Header.Set("X-Real-IP", c.realIP)
		}
		if got := extractClientIP(req); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
