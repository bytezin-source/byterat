package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// maybeAutoOverlay used to write the (up to 12 MB) inject while holding hub.mu.
// A device that stops reading must not freeze the rest of the hub.
func TestMaybeAutoOverlayWritesOutsideHubLock(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0o700); err != nil {
		t.Fatal(err)
	}
	h := NewHub(nil, nil, nil, nil, nil, nil, nil, NewDebugStore(), nil, nil)
	store := NewOverlayStore(t.TempDir())
	tpl, err := store.SaveTemplate("big", "", "", "com.alvo.app", strings.Repeat("x", 11<<20))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.UpsertMappings("uid-big", []string{"com.alvo.app"}, tpl.ID, overlayModeAlways); err != nil {
		t.Fatal(err)
	}
	h.overlays = store

	srv := httptest.NewServer(http.HandlerFunc(h.ServeDevice))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?role=device"
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteJSON(map[string]string{"type": "hello", "uid": "uid-big", "device": "fake"}); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := conn.ReadMessage(); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Time{})

	h.mu.Lock()
	d := h.devices["uid-big"]
	d.FgPackage = "com.alvo.app"
	serverConn := d.conn
	h.mu.Unlock()

	done := make(chan struct{})
	go func() {
		h.maybeAutoOverlay("uid-big", serverConn)
		close(done)
	}()

	time.Sleep(200 * time.Millisecond)
	select {
	case <-done:
		t.Skip("11 MB fit in the socket buffer; cannot observe blocking")
	default:
	}
	locked := make(chan struct{})
	go func() {
		h.mu.Lock()
		h.mu.Unlock()
		close(locked)
	}()
	select {
	case <-locked:
	case <-time.After(2 * time.Second):
		t.Fatal("hub.mu stayed held during the overlay write")
	}
}
