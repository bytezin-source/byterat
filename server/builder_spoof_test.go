package main

import "testing"

func TestZipHeaderSpoofArgsMatchPolicy(t *testing.T) {
	args := zipHeaderSpoofArgs()
	if zipHeaderSpoofEnabled {
		if len(args) != 0 {
			t.Fatalf("spoof enabled: expected no flags, got %v", args)
		}
		return
	}
	if len(args) != 1 || args[0] != "--no-zip-header-spoof" {
		t.Fatalf("spoof disabled: expected --no-zip-header-spoof, got %v", args)
	}
}

// Play Protect hard-blocks when the local-header spoof is active (see
// docs/operations/play-protect.md). If this fails, run the live install gate under Play
// Protect scanning on before accepting the flip.
func TestZipHeaderSpoofStaysDisabled(t *testing.T) {
	if zipHeaderSpoofEnabled {
		t.Fatal("zip header spoof re-enabled without a Play Protect install gate")
	}
}
