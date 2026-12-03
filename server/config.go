package main

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"log"
	"net/url"
	"os"
	"strings"
	"sync"
)

type TelegramConfig struct {
	BotToken       string `json:"bot_token"`
	SendInfo       bool   `json:"send_info"`
	FallbackNumber string `json:"fallback_number"`
}

type Config struct {
	PublicURL string         `json:"public_url"`
	Listen    string         `json:"listen"`
	Telegram  TelegramConfig `json:"telegram"`
	// ModuleKey is a static key for CI/Gradle: POST /api/dex/deploy with X-Module-Key: <key>.
	// Empty string disables the endpoint.
	ModuleKey string `json:"module_key,omitempty"`
	// UseDex enables pushing the DEX module to devices.
	// false means DEX is never sent, neither on connect nor through BroadcastDex.
	UseDex bool   `json:"use_dex"`
	AiKey  string `json:"ai_key"`
	// AiNoLimit disables the one-analysis-per-hour gate while testing Lina.
	AiNoLimit bool `json:"ai_no_limit"`
	// Domains is a pool of server URLs for devices (multi-server/failover).
	// Served publicly via GET /remote-config. Empty means only PublicURL.
	Domains []string `json:"domains,omitempty"`
	// RedisURL is the Redis address used for cross-server command and event routing.
	// Format: redis://:password@host:6379/0, or rediss:// for TLS.
	// Empty disables Redis and runs in single-instance mode.
	RedisURL string `json:"redis_url,omitempty"`
	// MirrorKey is generated automatically on first start.
	// It authenticates PUT /api/mirror between servers.
	// No manual setup required: it is exchanged through /api/peer/sync.
	MirrorKey string `json:"mirror_key,omitempty"`
	// PeerSynced pins the first peer exchange: after it, /api/peer/sync only
	// accepts the key already stored here.
	PeerSynced bool `json:"peer_synced,omitempty"`
	// DiagLog turns on full NDJSON capture (device events, routes) and asks
	// devices to stream on connect. Off by default; no panel UI.
	DiagLog bool `json:"diag_log,omitempty"`
}

// ConfigStore is a concurrency-safe config holder persisted to config.json.
// Changes made through /api/config apply without a server restart.
type ConfigStore struct {
	mu   sync.RWMutex
	cfg  Config
	path string
}

func NewConfigStore(path string) *ConfigStore {
	s := &ConfigStore{path: path}
	s.cfg = Config{PublicURL: "http://localhost:8080", Listen: ":8080"}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			if serr := s.saveLocked(); serr == nil {
				log.Println("config.json not found; defaults created")
			}
			return s
		}
		log.Printf("error reading config.json: %v; using defaults", err)
		return s
	}
	if err := json.Unmarshal(data, &s.cfg); err != nil {
		log.Printf("error parsing config.json: %v; using defaults", err)
		s.cfg = Config{PublicURL: "http://localhost:8080", Listen: ":8080"}
	}
	if s.cfg.Listen == "" {
		s.cfg.Listen = ":8080"
	}
	return s
}

func (s *ConfigStore) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// ApplyJSON merges a partial config body into the current one: fields absent
// from the JSON keep their stored value (a panel form or CLI client can post
// only what it changes). Server-managed fields are preserved by Update.
func (s *ConfigStore) ApplyJSON(r io.Reader) error {
	return s.ApplyJSONWith(r, nil)
}

// ApplyJSONWith is ApplyJSON plus a pin hook: the caller can restore fields the
// request must not change (for example owner-only secrets on an admin save).
func (s *ConfigStore) ApplyJSONWith(r io.Reader, pin func(*Config)) error {
	c := s.Get()
	if err := json.NewDecoder(io.LimitReader(r, 1<<16)).Decode(&c); err != nil {
		return err
	}
	if pin != nil {
		pin(&c)
	}
	return s.Update(c)
}

// Update validates and applies a new config. Listen cannot change at runtime;
// server-managed fields (mirror/module/Redis keys) are preserved because the
// panel form does not submit them.
func (s *ConfigStore) Update(c Config) error {
	c.PublicURL = strings.TrimSuffix(strings.TrimSpace(c.PublicURL), "/")
	c.Domains = normalizeDomains(c.Domains)
	if err := validateConfig(c); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c.Listen = s.cfg.Listen
	c.ModuleKey = s.cfg.ModuleKey
	c.MirrorKey = s.cfg.MirrorKey
	c.PeerSynced = s.cfg.PeerSynced
	c.RedisURL = s.cfg.RedisURL
	s.cfg = c
	return s.saveLocked()
}

// SetListen changes the listen address at startup only.
func (s *ConfigStore) SetListen(v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Listen = v
	return s.saveLocked()
}

// normalizeDomains cleans the list: trims spaces and trailing slashes,
// drops empty entries and duplicates, and preserves order.
func normalizeDomains(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, d := range in {
		d = strings.TrimSuffix(strings.TrimSpace(d), "/")
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func validateConfig(c Config) error {
	checkURL := func(raw, label string) error {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return &ConfigError{label + " deve ser uma URL http(s) completa"}
		}
		return nil
	}
	if err := checkURL(c.PublicURL, "public_url"); err != nil {
		return err
	}
	for _, d := range c.Domains {
		if err := checkURL(d, "cada servidor em domains"); err != nil {
			return err
		}
	}
	return nil
}

type ConfigError struct{ msg string }

func (e *ConfigError) Error() string { return e.msg }

// SetMirrorKey atomically updates MirrorKey and persists the config to disk.
func (s *ConfigStore) SetMirrorKey(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.MirrorKey = key
	return s.saveLocked()
}

// ConfirmMirrorKey handles a peer exchange. Even on the first sync the caller
// must prove the key already stored here (returned as current), so an anonymous
// caller cannot replace the key generated at startup. After the pin, later
// syncs may rotate the key with the same proof.
func (s *ConfigStore) ConfirmMirrorKey(newKey, presented string) (first, ok bool, current string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current = s.cfg.MirrorKey
	if newKey == "" {
		return false, false, current
	}
	if current != "" && subtle.ConstantTimeCompare([]byte(presented), []byte(current)) != 1 {
		return false, false, current
	}
	if !s.cfg.PeerSynced {
		s.cfg.MirrorKey = newKey
		s.cfg.PeerSynced = true
		_ = s.saveLocked()
		return true, true, newKey
	}
	if newKey != current {
		s.cfg.MirrorKey = newKey
		_ = s.saveLocked()
	}
	return false, true, newKey
}

// saveLocked writes the config atomically; it must run under s.mu (or before s is published).
func (s *ConfigStore) saveLocked() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return err
	}
	return os.Chmod(s.path, 0600)
}
