package main

import "testing"

func TestDuplicatePin(t *testing.T) {
	base := "2026-12-01T12:00:00Z"
	rec := func(at string) []PinRecord {
		return []PinRecord{{At: at, Pin: "123456", Pkg: "com.android.systemui"}}
	}

	if duplicatePin(nil, base, "123456", "com.android.systemui") {
		t.Fatal("empty history must not be a duplicate")
	}
	// The overlay and the click grabber can flush the same code milliseconds apart.
	if !duplicatePin(rec("2026-12-01T12:00:01Z"), "2026-12-01T12:00:03Z", "123456", "com.android.systemui") {
		t.Fatal("same code within the window must be deduplicated")
	}
	// Device clocks may run ahead/behind the server; compare the two stamps, not now().
	if !duplicatePin(rec("2026-12-01T12:00:05Z"), "2026-12-01T12:00:01Z", "123456", "com.android.systemui") {
		t.Fatal("device clock offset must still deduplicate")
	}
	if duplicatePin(rec("2026-12-01T11:59:40Z"), "2026-12-01T12:00:00Z", "123456", "com.android.systemui") {
		t.Fatal("same code outside the window must be kept")
	}
	if duplicatePin(rec(base), base, "654321", "com.android.systemui") {
		t.Fatal("different code must be kept")
	}
	if duplicatePin(rec(base), base, "123456", "com.itau") {
		t.Fatal("different package must be kept")
	}
	if duplicatePin([]PinRecord{{At: "not-a-time", Pin: "123456", Pkg: "com.android.systemui"}}, base, "123456", "com.android.systemui") {
		t.Fatal("unparsable stamps must fall back to keeping the record")
	}
}
