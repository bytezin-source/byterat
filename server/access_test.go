package main

import (
	"path/filepath"
	"testing"

	"github.com/gorilla/websocket"
)

func TestDeviceAccessPolicy(t *testing.T) {
	h := NewHub(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h.mu.Lock()
	h.devices["own"] = &Device{Uid: "own", WorkerNick: "w1"}
	h.devices["other"] = &Device{Uid: "other", WorkerNick: "w2"}
	h.devices["hidden"] = &Device{Uid: "hidden", WorkerNick: "w1", HiddenFrom: []string{"u-w1"}}
	h.remoteDevices["remote-own"] = &Device{Uid: "remote-own", WorkerNick: "w1"}
	h.remoteDevices["remote-other"] = &Device{Uid: "remote-other", WorkerNick: "w2"}
	h.devices["remote-hidden"] = &Device{Uid: "remote-hidden", WorkerNick: "w2"}
	h.mu.Unlock()

	owner := &User{ID: "u-owner", Role: RoleOwner}
	worker := &User{ID: "u-w1", Role: RoleWorker, Nick: "w1"}
	otherWorker := &User{ID: "u-w2", Role: RoleWorker, Nick: "w2"}
	vbiver := &User{ID: "u-v", Role: RoleVbiver}
	trafer := &User{ID: "u-t", Role: RoleTrafer}

	cases := []struct {
		name    string
		user    *User
		uid     string
		allowed bool
		found   bool
	}{
		{"owner any", owner, "other", true, true},
		{"worker own", worker, "own", true, true},
		{"worker foreign", worker, "other", false, true},
		{"worker hidden", worker, "hidden", false, true},
		{"worker remote own", worker, "remote-own", true, true},
		{"worker remote foreign", worker, "remote-other", false, true},
		{"other worker remote own", otherWorker, "remote-own", false, true},
		{"vbiver any", vbiver, "other", true, true},
		{"trafer none", trafer, "own", false, true},
		{"unknown", owner, "ghost", false, false},
	}
	for _, c := range cases {
		allowed, found := h.DeviceAccess(c.user, c.uid)
		if allowed != c.allowed || found != c.found {
			t.Errorf("%s: got allowed=%v found=%v, want %v %v", c.name, allowed, found, c.allowed, c.found)
		}
	}
}

func TestEventToUIRespectsVisibility(t *testing.T) {
	h := NewHub(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	owner := &User{ID: "u-owner", Role: RoleOwner}
	worker := &User{ID: "u-w1", Role: RoleWorker, Nick: "w1"}
	other := &User{ID: "u-w2", Role: RoleWorker, Nick: "w2"}

	newClient := func(u *User) (*websocket.Conn, *UIClient) {
		conn := &websocket.Conn{}
		return conn, &UIClient{conn: conn, user: u, msgs: make(chan []byte, 4), frames: make(chan []byte, 1), done: make(chan struct{})}
	}
	drain := func(c *UIClient) int {
		n := 0
		for {
			select {
			case <-c.msgs:
				n++
			default:
				return n
			}
		}
	}

	ownConn, ownCli := newClient(worker)
	otherConn, otherCli := newClient(other)
	ownerConn, ownerCli := newClient(owner)
	h.mu.Lock()
	h.ui[ownConn] = ownCli
	h.ui[otherConn] = otherCli
	h.ui[ownerConn] = ownerCli
	h.devices["own"] = &Device{Uid: "own", WorkerNick: "w1"}
	h.devices["hidden"] = &Device{Uid: "hidden", WorkerNick: "w1", HiddenFrom: []string{"u-w1"}}
	h.devices["other"] = &Device{Uid: "other", WorkerNick: "w2"}
	h.eventToUILocked(map[string]any{"event": "x"}, "own")
	h.eventToUILocked(map[string]any{"event": "x"}, "hidden")
	h.eventToUILocked(map[string]any{"event": "x"}, "other")
	h.mu.Unlock()

	if got := drain(ownCli); got != 1 {
		t.Fatalf("owner worker got %d events, want own only (1)", got)
	}
	if got := drain(otherCli); got != 1 {
		t.Fatalf("foreign worker got %d events, want other only (1)", got)
	}
	if got := drain(ownerCli); got != 3 {
		t.Fatalf("owner got %d events, want 3", got)
	}
}

func TestConfirmMirrorKeyPinsFirstSync(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store := NewConfigStore(path)
	store.cfg.MirrorKey = "mirror-original-key"
	if err := store.saveLocked(); err != nil {
		t.Fatal(err)
	}

	if first, ok := store.ConfirmMirrorKey("first-key-0123456789", ""); !first || !ok {
		t.Fatalf("first sync: first=%v ok=%v", first, ok)
	}
	if _, ok := store.ConfirmMirrorKey("attacker-key-0123456789", ""); ok {
		t.Fatal("sync without the pinned key must fail")
	}
	if _, ok := store.ConfirmMirrorKey("attacker-key-0123456789", "first-key-0123456789"); !ok {
		t.Fatal("sync with the pinned key must pass")
	}
	if store.Get().MirrorKey != "attacker-key-0123456789" {
		t.Fatalf("key not rotated with proof: %q", store.Get().MirrorKey)
	}

	// The pin survives a restart.
	reopened := NewConfigStore(path)
	if _, ok := reopened.ConfirmMirrorKey("another-key-0123456789", ""); ok {
		t.Fatal("pin did not survive reload")
	}
	if _, ok := reopened.ConfirmMirrorKey("another-key-0123456789", "attacker-key-0123456789"); !ok {
		t.Fatal("stored key rejected after reload")
	}
}

func TestConfigRejectsBadURLs(t *testing.T) {
	cases := []Config{
		{PublicURL: "example.com"},
		{PublicURL: "http://ok", Domains: []string{"ftp://x"}},
		{PublicURL: "http://ok", Domains: []string{"http://"}},
	}
	for _, c := range cases {
		if err := validateConfig(c); err == nil {
			t.Errorf("expected error for %+v", c)
		}
	}
	if err := validateConfig(Config{PublicURL: "https://ok.example"}); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
}

func TestConfigUpdatePreservesServerFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	store := NewConfigStore(path)
	store.cfg.ModuleKey = "module-secret"
	store.cfg.MirrorKey = "mirror-secret"
	store.cfg.PeerSynced = true
	store.cfg.RedisURL = "redis://localhost:6379/0"
	if err := store.saveLocked(); err != nil {
		t.Fatal(err)
	}

	next := store.Get()
	next.PublicURL = "https://panel.example"
	next.Domains = []string{"https://mirror.example"}
	next.Telegram.ChatID = "-100"
	next.UseDex = true
	if err := store.Update(next); err != nil {
		t.Fatal(err)
	}

	got := store.Get()
	if got.PublicURL != "https://panel.example" || len(got.Domains) != 1 || got.Telegram.ChatID != "-100" || !got.UseDex {
		t.Fatalf("panel fields not applied: %+v", got)
	}
	if got.ModuleKey != "module-secret" || got.MirrorKey != "mirror-secret" || !got.PeerSynced || got.RedisURL == "" {
		t.Fatalf("server fields lost on update: %+v", got)
	}
}

func TestTailBufferKeepsLastBytes(t *testing.T) {
	var b tailBuffer
	b.max = 10
	for i := 0; i < 5; i++ {
		_, _ = b.Write([]byte("12345"))
	}
	if got := b.String(); got != "1234512345" {
		t.Fatalf("tail = %q", got)
	}
}
