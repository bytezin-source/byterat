package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Public pages and static assets.
func registerPublicRoutes(mux *http.ServeMux, dep *routeDeps) {
	// Public pages (no authentication).
	mux.HandleFunc("GET /login", serveStatic("login.html", "text/html; charset=utf-8"))
	// Product landing page: standalone (../landing.html) and as a panel subpage.
	mux.HandleFunc("GET /landing", serveStatic("landing.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /site", serveStatic("landing.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /style.css", serveStatic("style.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /login.css", serveStatic("login.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /assets/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		if name != filepath.Base(name) || strings.Contains(name, "..") {
			http.NotFound(w, r)
			return
		}
		ct := map[string]string{
			".png": "image/png", ".svg": "image/svg+xml", ".webp": "image/webp",
		}[strings.ToLower(filepath.Ext(name))]
		if ct == "" {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join("panel", "assets", name))
		if err != nil {
			data, err = staticFS.ReadFile("static/assets/" + name)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	})
	// BTMOB injection catalog: one self-contained HTML per bank. Loaded lazily
	// by the inject tab and previewed in a sandboxed same-origin iframe.
	mux.HandleFunc("GET /injections/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		if name != filepath.Base(name) || strings.Contains(name, "..") {
			http.NotFound(w, r)
			return
		}
		ext := strings.ToLower(filepath.Ext(name))
		ct := map[string]string{".html": "text/html; charset=utf-8", ".json": "application/json; charset=utf-8"}[ext]
		if ct == "" {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join("panel", "injections", name))
		if err != nil {
			data, err = panelFS.ReadFile("panel/injections/" + name)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	})
	mux.HandleFunc("GET /invite", serveStatic("invite.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /invite/{code}", serveStatic("invite.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /sounds/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("file")
		if !strings.HasSuffix(name, ".mp3") {
			http.Error(w, "não encontrado", http.StatusNotFound)
			return
		}
		data, err := staticFS.ReadFile("static/sounds/" + name)
		if err != nil {
			http.Error(w, "não encontrado", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	})

	// Public server list for devices (multi-server/failover).
	// Unauthenticated: the device fetches the list before opening its WebSocket.
	mux.HandleFunc("GET /remote-config", func(w http.ResponseWriter, r *http.Request) {
		c := dep.store.Get()
		domains := c.Domains
		if len(domains) == 0 && c.PublicURL != "" {
			domains = []string{c.PublicURL}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"domains": domains})
	})

	// Main page and aliases require authentication.
	mux.HandleFunc("GET /{$}", dep.auth.Require(serveStatic("index.html", "text/html; charset=utf-8")))
	mux.HandleFunc("GET /build", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/#build", http.StatusFound)
	})
	mux.HandleFunc("GET /devices", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/#devices", http.StatusFound)
	})

	// Server list for the panel (authenticated GET).
	mux.HandleFunc("GET /api/domains", dep.auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		c := dep.store.Get()
		domains := c.Domains
		if len(domains) == 0 && c.PublicURL != "" {
			domains = []string{c.PublicURL}
		}
		writeJSON(w, http.StatusOK, map[string]any{"domains": domains})
	}))
}
