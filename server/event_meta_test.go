package main

import (
	"testing"
	"time"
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
