package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestNotifSeedResultKeepsReason(t *testing.T) {
	result, recs := notifSeedResult("uid-1", "2026-12-01T12:00:00Z", map[string]any{
		"ok": false, "error": "listener_disconnected", "notifs": []any{},
	})
	if len(recs) != 0 {
		t.Fatalf("failed read archived %d records", len(recs))
	}
	if result["ok"] != false || result["error"] != "listener_disconnected" || result["count"] != 0 {
		t.Fatalf("result = %#v", result)
	}
}

func TestNotifSeedResultEmptyIsSuccess(t *testing.T) {
	result, recs := notifSeedResult("uid-1", "2026-12-01T12:00:00Z", map[string]any{
		"ok": true, "notifs": []any{},
	})
	if result["ok"] != true || result["error"] != "" || result["count"] != 0 {
		t.Fatalf("result = %#v", result)
	}
	if len(recs) != 0 {
		t.Fatalf("empty success archived %d records", len(recs))
	}
}

func TestNotifSeedResultMissingOKIsLegacySuccess(t *testing.T) {
	result, recs := notifSeedResult("uid-1", "2026-12-01T12:00:00Z", map[string]any{
		"notifs": []any{map[string]any{"pkg": "com.bank", "title": "T", "text": "X", "ts": float64(1700000000000)}},
	})
	if result["ok"] != true || result["count"] != 1 || len(recs) != 1 {
		t.Fatalf("result=%#v recs=%d", result, len(recs))
	}
	if recs[0].At != "2023-11-14T22:13:20Z" || recs[0].Pkg != "com.bank" {
		t.Fatalf("record = %#v", recs[0])
	}
}

func TestNotifSeedResultDefaultReason(t *testing.T) {
	result, _ := notifSeedResult("uid-1", "", map[string]any{"ok": false})
	if result["error"] != "read_failed" {
		t.Fatalf("error = %v", result["error"])
	}
}

// The device answer must reach the panel even when nothing was archived: this
// is what distinguishes an empty curtain from a disconnected listener.
func TestNotifListForwardsResult(t *testing.T) {
	h := minimalHub("uid-1")
	cli := &UIClient{
		conn: &websocket.Conn{}, user: &User{ID: "u-owner", Role: RoleOwner},
		msgs: make(chan []byte, 8), frames: make(chan []byte, 1), done: make(chan struct{}),
	}
	h.ui = make(map[*websocket.Conn]*UIClient)
	h.ui[cli.conn] = cli

	callDeviceEvent(h, map[string]any{
		"event": "notif_list", "ok": false, "error": "permission_missing", "notifs": []any{},
	})

	select {
	case raw := <-cli.msgs:
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		if msg["event"] != "notif_seed_result" || msg["ok"] != false || msg["error"] != "permission_missing" {
			t.Fatalf("msg = %#v", msg)
		}
	case <-time.After(time.Second):
		t.Fatal("no notif_seed_result reached the panel")
	}
}

func TestNotifReadQueuedTellsPanel(t *testing.T) {
	cli := &UIClient{msgs: make(chan []byte, 1)}
	notifReadQueuedLocked(cli, "uid-1", map[string]any{"action": "read_notifs"}, "device_offline")
	select {
	case raw := <-cli.msgs:
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil {
			t.Fatal(err)
		}
		if msg["event"] != "notif_seed_result" || msg["ok"] != false || msg["error"] != "device_offline" {
			t.Fatalf("msg = %#v", msg)
		}
	default:
		t.Fatal("queued read sent no result")
	}
	// Other commands must not produce a notification result.
	notifReadQueuedLocked(cli, "uid-1", map[string]any{"action": "read_sms"}, "device_offline")
	select {
	case raw := <-cli.msgs:
		t.Fatalf("unexpected result: %s", raw)
	default:
	}
}

func TestNotifSeedResultCapsAndCountsRealRecords(t *testing.T) {
	result, recs := notifSeedResult("uid-1", "2026-12-01T12:00:00Z", map[string]any{
		"ok": true,
		"notifs": []any{
			"lixo",
			map[string]any{"pkg": "com.bank", "title": "T", "text": strings.Repeat("x", 5000), "ts": float64(1700000000000)},
		},
	})
	if result["count"] != 1 || len(recs) != 1 {
		t.Fatalf("result=%#v recs=%d", result, len(recs))
	}
	if len(recs[0].Text) != 1000 {
		t.Fatalf("text len = %d", len(recs[0].Text))
	}

	result, _ = notifSeedResult("uid-1", "", map[string]any{"ok": false, "error": "weird"})
	if result["error"] != "read_failed" {
		t.Fatalf("reason = %v", result["error"])
	}
}

func TestNotifArchiveSeedDedupes(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0700); err != nil {
		t.Fatal(err)
	}
	a := NewNotifArchive()
	rec := NotifRecord{At: "2026-12-01T12:00:00Z", Pkg: "com.bank", Title: "Pix", Text: "R$ 1"}
	a.AppendSeed("uid-1", rec)
	a.AppendSeed("uid-1", rec)
	if got := a.load("uid-1"); len(got) != 1 {
		t.Fatalf("records = %d", len(got))
	}
	rec.Text = "R$ 2"
	a.AppendSeed("uid-1", rec)
	if got := a.load("uid-1"); len(got) != 2 {
		t.Fatalf("distinct record lost: %d", len(got))
	}
}
