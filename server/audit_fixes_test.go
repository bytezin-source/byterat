package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// newAuditHub isolates the cwd: NewHub reads/writes data/ on the package dir,
// so without a temp dir a test run would overwrite the live roster.
func newAuditHub(t *testing.T) *Hub {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0o700); err != nil {
		t.Fatal(err)
	}
	return NewHub(nil, nil, nil, nil, nil, nil, nil, NewDebugStore(), nil, nil)
}

// P1-2: a device that exists only in remoteDevices (Redis peer) has no local
// roster entry; DELETE /api/keylog must not dereference a nil Device.
func TestDeleteKeylogRemoteDevice(t *testing.T) {
	h := newAuditHub(t)
	h.remoteDevices["remote-1"] = &Device{Uid: "remote-1"}

	req := httptest.NewRequest(http.MethodDelete, "/api/keylog?uid=remote-1", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUserKey{}, &User{ID: "owner-1", Role: RoleOwner}))
	rec := httptest.NewRecorder()

	handleDeleteKeylog(h)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}

	// The local path still clears the in-memory log.
	h.devices["local-1"] = &Device{Uid: "local-1", Keylog: []KeylogRecord{{Text: "abc"}}}
	req = httptest.NewRequest(http.MethodDelete, "/api/keylog?uid=local-1", nil)
	req = req.WithContext(context.WithValue(req.Context(), ctxUserKey{}, &User{ID: "owner-1", Role: RoleOwner}))
	rec = httptest.NewRecorder()
	handleDeleteKeylog(h)(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("local status = %d", rec.Code)
	}
	if h.devices["local-1"].Keylog != nil {
		t.Fatal("local keylog was not cleared")
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

// P1-1: unique unauthenticated hellos must stop growing the roster at the cap
// and evict the oldest offline device first.
func TestRosterCapEvictsOldestOffline(t *testing.T) {
	h := newAuditHub(t)
	h.maxDevices = 5
	srv := httptest.NewServer(http.HandlerFunc(h.ServeDevice))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?role=device"

	openHello := func(uid string) *websocket.Conn {
		t.Helper()
		conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := conn.WriteJSON(map[string]string{"type": "hello", "uid": uid, "device": "fake"}); err != nil {
			t.Fatal(err)
		}
		// Wait until the server answered the hello (queued commands).
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Fatalf("%s: no hello answer: %v", uid, err)
		}
		return conn
	}

	register := func(uid string) {
		t.Helper()
		conn := openHello(uid)
		_ = conn.Close()
		waitFor(t, uid+" offline", func() bool {
			h.mu.Lock()
			defer h.mu.Unlock()
			d, ok := h.devices[uid]
			return ok && !d.Online
		})
	}

	for i := 0; i < 5; i++ {
		register(fmt.Sprintf("dev-%d", i))
	}
	for i := 5; i < 10; i++ {
		register(fmt.Sprintf("dev-%d", i))
	}

	h.mu.Lock()
	n := len(h.devices)
	_, oldest := h.devices["dev-0"]
	_, newest := h.devices["dev-9"]
	h.mu.Unlock()
	if n != 5 {
		t.Fatalf("roster len = %d, want cap 5", n)
	}
	if oldest {
		t.Fatal("oldest device was not evicted")
	}
	if !newest {
		t.Fatal("newest device missing")
	}

	// Hard cap even while every slot is online: the oldest live device is
	// retired instead of letting the roster grow.
	var live []*websocket.Conn
	for i := 10; i < 17; i++ {
		live = append(live, openHello(fmt.Sprintf("dev-%d", i)))
	}
	h.mu.Lock()
	n = len(h.devices)
	h.mu.Unlock()
	if n != 5 {
		t.Fatalf("online roster len = %d, want hard cap 5", n)
	}
	for _, conn := range live {
		_ = conn.Close()
	}

	// Let the async roster save finish before the temp dir is restored.
	waitFor(t, "roster save", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return !h.saveRunning
	})
}

// P1-3: a UI socket that stops reading must be removed after the pong deadline.
func TestUIWebSocketReapedOnPongTimeout(t *testing.T) {
	h := newAuditHub(t)
	h.uiReadTimeout = 80 * time.Millisecond
	h.uiPingInterval = 20 * time.Millisecond
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeUI(w, r, &User{ID: "owner-1", Role: RoleOwner})
	}))
	defer srv.Close()
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?role=ui"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Deliberately do not read: no pong is sent, so the read deadline expires.
	waitFor(t, "ui client cleanup", func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		return len(h.ui) == 0
	})

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
	}
}
