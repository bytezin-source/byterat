// Package main implements the 159 TEAM control panel: the HTTP API, the
// WebSocket hub, authentication, the APK build pipeline and device command
// routing.
//
// The server is self-contained. Static assets are embedded, mutable state
// lives in JSON files under data/, and config.json is managed through
// ConfigStore so changes apply without a restart.
package main

import (
	"embed"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/acme/autocert"
)

//go:embed static
var staticFS embed.FS

// panelFS is the factory copy of the panel. It is the fallback when an
// operator-deleted override no longer exists on disk, so deleting index.html
// or style.css cannot brick the panel.
//
//go:embed panel
var panelFS embed.FS

// panelAllowed lists the files that may be overwritten through /api/panel.
var panelAllowed = map[string]string{
	"index.html":  "text/html; charset=utf-8",
	"style.css":   "text/css; charset=utf-8",
	"login.html":  "text/html; charset=utf-8",
	"login.css":   "text/css; charset=utf-8",
	"invite.html": "text/html; charset=utf-8",
}

// serveStatic first looks in panel/ on disk for hot replacement and falls
// back to the embedded copy when the file is missing.
// no-store prevents browsers from keeping a stale index.html for weeks,
// whose build form would not send new fields (such as the avatar).
func serveStatic(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := panelAllowed[name]; ok {
			diskPath := filepath.Join("panel", name)
			if data, err := os.ReadFile(diskPath); err == nil {
				w.Header().Set("Content-Type", contentType)
				w.Header().Set("Cache-Control", "no-store, max-age=0")
				w.Header().Set("X-Panel-Source", "disk")
				_, _ = w.Write(data)
				return
			}
			if data, err := panelFS.ReadFile("panel/" + name); err == nil {
				w.Header().Set("Content-Type", contentType)
				w.Header().Set("Cache-Control", "no-store, max-age=0")
				w.Header().Set("X-Panel-Source", "embed")
				_, _ = w.Write(data)
				return
			}
		}
		data, err := staticFS.ReadFile("static/" + name)
		if err != nil {
			http.Error(w, "não encontrado", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store, max-age=0")
		_, _ = w.Write(data)
	}
}

// securityHeaders adds browser protections to every response.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		// Inline scripts/handlers and Leaflet/fonts are part of the pages. Map
		// tiles are the only remote images; the preview iframe is same-origin.
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self' 'unsafe-inline' https:; "+
				"style-src 'self' 'unsafe-inline' https:; "+
				"font-src 'self' data: https:; "+
				"img-src 'self' data: blob: https:; "+
				"media-src 'self' data: blob: https:; "+
				"connect-src 'self' ws: wss: https:; frame-src 'self' https:; form-action 'self'; "+
				"base-uri 'self'; object-src 'none'; frame-ancestors 'none'")
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

// newHTTPServer applies timeouts. WriteTimeout stays 0 because downloads and
// WebSockets can legitimately take longer than any fixed deadline.
func newHTTPServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Minute,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
}

// limitBody caps the whole request body, not just multipart memory. Without
// it a caller can stream gigabytes into /tmp before the per-part check runs.
func limitBody(w http.ResponseWriter, r *http.Request, max int64) {
	r.Body = http.MaxBytesReader(w, r.Body, max)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	// API payloads carry OTP/SMS/config; do not let a shared browser keep them.
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// hardenSecretFiles removes group/world read from files that carry secrets
// (the bcrypt owner password, Telegram api_hash, a revoked bot token backup).
func hardenSecretFiles() {
	for _, p := range []string{".env", "tg_config.json", "config.json.bak"} {
		_ = os.Chmod(p, 0600)
	}
}

func main() {
	loadDotEnv(".env")
	hardenSecretFiles()
	store := NewConfigStore("config.json")
	applyEnvConfig(store)
	cfg := store.Get()

	// Generate a key for cross-server mirroring on first start.
	if store.Get().MirrorKey == "" {
		if key := randHex(16); key != "" {
			if err := store.SetMirrorKey(key); err != nil {
				log.Printf("could not save mirror_key: %v", err)
			} else {
				log.Printf("mirror_key generated automatically")
			}
		}
	}

	for _, dir := range []string{"builds", "public", "uploads", "data", "data/modules", "data/avatars", "panel"} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("could not create directory %s: %v", dir, err)
		}
	}

	initDexBuildDir()
	auth := NewAuthStore("data/users.json", store)
	invStore := NewInviteStore("data/invites.json")
	teamStore := NewTeamStore("data/teams.json")
	ls := NewLogStore("data/vbiver_logs.json")
	smsArch := NewSmsArchive()
	notifArch := NewNotifArchive()
	leadArch := NewLeadArchive()
	cardArch := NewCardArchive()
	twStore := NewTwStore("data/tw_wallets.json")
	dbg := NewDebugStore()
	overlayStore := NewOverlayStore(".")
	tgLinks := NewTelegramLinkStore("data/tg_links.json")
	tgCodes := NewTelegramCodeStore(10 * time.Minute)
	hub := NewHub(NewFcmSender("service_account.json"), NewTelegramSender(store, tgLinks, auth), ls, smsArch, notifArch, leadArch, NewGrabStore(), dbg, store, overlayStore)
	hub.tg.SetVisibility(func(u *User, uid string) bool {
		allowed, _ := hub.DeviceAccess(u, uid)
		return allowed
	})
	tgBot := NewTelegramBot(store, auth, tgLinks, tgCodes)
	go tgBot.Run()
	hub.cardArchive = cardArch
	diagStore := NewDiagStore()
	hub.diagStore = diagStore
	routeLog := NewRouteLog()
	serverID := func() string {
		h, _ := os.Hostname()
		return h + cfg.Listen
	}()
	hub.initRedis(newRedisHub(cfg.RedisURL, serverID))
	go hub.RelayLoop()
	campaigns := NewCampaignStore("keys")
	builder := NewBuilder(store, hub, campaigns)

	mux := http.NewServeMux()

	deps := &routeDeps{
		auth:      auth,
		invites:   invStore,
		teams:     teamStore,
		logs:      ls,
		sms:       smsArch,
		notifs:    notifArch,
		leads:     leadArch,
		cards:     cardArch,
		tw:        twStore,
		debug:     dbg,
		overlays:  overlayStore,
		diag:      diagStore,
		hub:       hub,
		campaigns: campaigns,
		builder:   builder,
		store:     store,
		tg:        tgBot,
	}
	registerPublicRoutes(mux, deps)
	registerAuthRoutes(mux, deps)
	registerTelegramRoutes(mux, deps)
	registerTtsRoutes(mux, deps)
	registerDeviceRoutes(mux, deps)
	registerDataRoutes(mux, deps)
	registerTransferRoutes(mux, deps)
	registerMiscRoutes(mux, deps)

	log.Printf("server listening on %s", cfg.Listen)

	// Automatic HTTPS certificates through Let's Encrypt
	if cfg.Listen == ":443" || cfg.Listen == ":https" {
		// Extract the domain from public_url
		domain := strings.TrimPrefix(cfg.PublicURL, "https://")
		domain = strings.TrimPrefix(domain, "http://")
		domain = strings.Split(domain, "/")[0]

		certManager := autocert.Manager{
			Prompt:     autocert.AcceptTOS,
			HostPolicy: autocert.HostWhitelist(domain),
			Cache:      autocert.DirCache("certs"),
		}

		server := newHTTPServer(":443", securityHeaders(diagRouteLogger(mux, store, routeLog, auth)))
		server.TLSConfig = certManager.TLSConfig()

		// HTTP redirect to HTTPS
		go func() { _ = newHTTPServer(":80", certManager.HTTPHandler(nil)).ListenAndServe() }()

		log.Printf("HTTPS server started for domain %s", domain)
		if err := server.ListenAndServeTLS("", ""); err != nil {
			log.Fatal(err)
		}
	} else {
		// HTTP mode (development)
		if err := newHTTPServer(cfg.Listen, securityHeaders(diagRouteLogger(mux, store, routeLog, auth))).ListenAndServe(); err != nil {
			log.Fatal(err)
		}
	}
}

// serveAPK sends an APK file with no-store caching so browsers always fetch
// fresh bytes. http.ServeFile propagates ETag/Last-Modified which allows 304
// responses; for binary downloads we always want the current file on disk.
func serveAPK(w http.ResponseWriter, r *http.Request, path, filename string) {
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	ascii := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, filename)
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+ascii+`"; filename*=UTF-8''`+url.PathEscape(filename))
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
	http.ServeContent(w, r, filename, fi.ModTime(), f)
}

func sanitizeName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'а' && r <= 'я', r >= 'А' && r <= 'Я', r == 'ё', r == 'Ё':
			b.WriteRune(r)
		case r == '.', r == '_', r == '-':
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "app"
	}
	return b.String()
}
