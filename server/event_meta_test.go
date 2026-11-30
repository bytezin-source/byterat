package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestEventTimestampMsBounds(t *testing.T) {
	if got := eventTimestampMs(float64(1700000000000)); got != 1700000000000 {
		t.Fatalf("valid ts: %d", got)
	}
	if got := eventTimestampMs(float64(42)); got != 0 {
		t.Fatalf("pre-2000 ts accepted: %d", got)
	}
	if got := eventTimestampMs(time.Now().Add(48 * time.Hour).UnixMilli()); got != 0 {
		t.Fatal("ts beyond +24h accepted")
	}
	if got := eventTimestampMs("1700000000000"); got != 0 {
		t.Fatal("string ts accepted")
	}
}

func TestStampEventTimeKeepsDeviceClockAndAddsReceiveTime(t *testing.T) {
	h := &Hub{}
	payload := map[string]any{"event": "sms_in", "ts": float64(1700000000000)}
	h.stampEventTime(payload)

	if payload["at"] != "2023-11-14T22:13:20Z" {
		t.Fatalf("at = %v", payload["at"])
	}
	if payload["rx_at"] == nil || payload["rx_at"] == "" {
		t.Fatal("rx_at missing")
	}
	if payload["ts"] != int64(1700000000000) {
		t.Fatalf("ts normalized to %T", payload["ts"])
	}
}

func TestStampEventTimeFallsBackToReceiveTime(t *testing.T) {
	h := &Hub{}
	payload := map[string]any{"event": "sms_in", "ts": float64(1)}
	h.stampEventTime(payload)

	if _, ok := payload["ts"]; ok {
		t.Fatal("invalid ts kept")
	}
	if payload["at"] == "" || payload["at"] == nil {
		t.Fatal("at missing")
	}
}

func TestEventAlreadySeenLockedIsPerKindHighWater(t *testing.T) {
	h := &Hub{saveRunning: true}
	d := &Device{}

	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(100)}); dup {
		t.Fatal("first sms flagged as duplicate")
	}
	if d.SmsAck != 100 {
		t.Fatalf("SmsAck = %d", d.SmsAck)
	}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(100)}); !dup {
		t.Fatal("sms replay not dropped")
	}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(99)}); !dup {
		t.Fatal("older sms not dropped")
	}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(101)}); dup {
		t.Fatal("new sms flagged as duplicate")
	}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "phish", "oid": float64(100)}); dup {
		t.Fatal("phish mark shares the sms high-water")
	}
	if d.PhishAck != 100 {
		t.Fatalf("PhishAck = %d", d.PhishAck)
	}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"event": "screen_state"}); dup {
		t.Fatal("event without oid flagged as duplicate")
	}
}

func TestStampEventTimeNormalizesNonStringAt(t *testing.T) {
	h := &Hub{}
	for _, at := range []any{float64(1700000000000), int64(1700000000000), nil, ""} {
		payload := map[string]any{"event": "pin_grabbed", "at": at}
		h.stampEventTime(payload)
		s, ok := payload["at"].(string)
		if !ok || s == "" {
			t.Fatalf("at %T(%v) not normalized: %#v", at, at, payload["at"])
		}
		if _, err := time.Parse(time.RFC3339, s); err != nil {
			t.Fatalf("at %T not RFC3339: %q", at, s)
		}
	}
}

// A malformed `at` used to panic inside h.mu and wedge the deferred cleanup on
// the same mutex. handleDeviceEvent must return with the lock released.
func TestHandleDeviceEventNonStringAtDoesNotWedgeHub(t *testing.T) {
	for _, at := range []any{float64(42), nil} {
		h := &Hub{connUid: map[*websocket.Conn]string{nil: "uid-1"}}
		h.devices = map[string]*Device{"uid-1": {}}
		data, _ := json.Marshal(map[string]any{
			"type": "event", "event": "pin_grabbed", "pin": "1234", "at": at,
		})
		done := make(chan struct{})
		go func() {
			h.handleDeviceEvent(nil, true, data)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatalf("handleDeviceEvent hung for at=%v", at)
		}
		if got := len(h.devices["uid-1"].Pins); got != 1 {
			t.Fatalf("pin not stored for at=%v (pins=%d)", at, got)
		}
		locked := make(chan struct{})
		go func() {
			h.mu.Lock()
			h.mu.Unlock()
			close(locked)
		}()
		select {
		case <-locked:
		case <-time.After(time.Second):
			t.Fatalf("hub.mu still held after at=%v", at)
		}
	}
}

func TestEventAlreadySeenClampsFutureOid(t *testing.T) {
	h := &Hub{saveRunning: true}
	now := time.Now().UnixMilli()
	d := &Device{SmsAck: now + 2*3600*1000, PhishAck: now + 24*3600*1000}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(now)}); dup {
		t.Fatal("real sms dropped behind a future mark")
	}
	if d.SmsAck > time.Now().UnixMilli() {
		t.Fatalf("SmsAck still in the future: %d", d.SmsAck)
	}
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "phish", "oid": float64(now)}); dup {
		t.Fatal("real phish dropped behind a future mark")
	}
	// A future event must not advance the mark, so the next real event in the
	// same millisecond still passes.
	future := float64(time.Now().UnixMilli() + 2*3600*1000)
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": future}); dup {
		t.Fatal("future event flagged as duplicate")
	}
	time.Sleep(2 * time.Millisecond)
	if dup, _ := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(time.Now().UnixMilli())}); dup {
		t.Fatal("real event behind a future event dropped")
	}
	// An oid beyond the +24h bound still goes through the float fallback and
	// must not push the mark past the server clock.
	dup, oid := h.eventAlreadySeenLocked(d, map[string]any{"outbox": "sms", "oid": float64(now + 48*3600*1000)})
	if dup || oid == 0 {
		t.Fatalf("out-of-bound oid dropped (dup=%v oid=%d)", dup, oid)
	}
	if d.SmsAck > time.Now().UnixMilli() {
		t.Fatalf("SmsAck in the future after fallback: %d", d.SmsAck)
	}
}

// minimalHub builds just enough Hub state for handleDeviceEvent without a
// network: a mapped connection and one device.
func minimalHub(uid string) *Hub {
	return &Hub{
		connUid: map[*websocket.Conn]string{nil: uid},
		devices: map[string]*Device{uid: {}},
	}
}

func callDeviceEvent(h *Hub, payload map[string]any) {
	data, _ := json.Marshal(payload)
	h.handleDeviceEvent(nil, true, data)
}

// Both early exits used to unlock explicitly and then run the deferred unlock
// again, panicking with "unlock of unlocked mutex".
func TestHandleDeviceEventEarlyExitsReleaseLockOnce(t *testing.T) {
	h := minimalHub("uid-1")
	delete(h.devices, "uid-1")
	callDeviceEvent(h, map[string]any{"event": "pin_grabbed", "pin": "1234"})
	h.mu.Lock()
	h.mu.Unlock()

	h = minimalHub("uid-1")
	h.devices["uid-1"].SmsAck = time.Now().UnixMilli()
	callDeviceEvent(h, map[string]any{
		"event": "sms_in", "outbox": "sms", "from": "x", "text": "y",
		"oid": float64(time.Now().UnixMilli() - 1000),
	})
	h.mu.Lock()
	h.mu.Unlock()
}

// The recovered panic in handleDeviceEvent could hide a nil redis while the
// hub is being built or in tests.
func TestHandleDeviceEventStateWithoutRedisDoesNotPanic(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	h := minimalHub("uid-1")
	callDeviceEvent(h, map[string]any{"event": "screen_state", "on": true})
	if strings.Contains(buf.String(), "device event panic") {
		t.Fatalf("screen_state panicked:\n%s", buf.String())
	}
}
