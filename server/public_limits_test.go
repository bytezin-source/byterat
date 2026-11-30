package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestTwRegisterCapEvictsOldest(t *testing.T) {
	old := twWalletMax
	twWalletMax = 3
	t.Cleanup(func() { twWalletMax = old })

	s := NewTwStore(filepath.Join(t.TempDir(), "tw.json"))
	for i := 0; i < 4; i++ {
		id := fmt.Sprintf("dev-%d", i)
		s.Register(id, "sol-address", "")
		s.mu.Lock()
		s.wallets[id].UpdatedAt = int64(i + 1) // deterministic order
		s.mu.Unlock()
	}
	if got := len(s.wallets); got != 3 {
		t.Fatalf("wallet count = %d, want cap 3", got)
	}
	if _, ok := s.wallets["dev-0"]; ok {
		t.Fatal("oldest wallet was not evicted")
	}
	if _, ok := s.wallets["dev-3"]; !ok {
		t.Fatal("newest wallet missing")
	}
}

func TestPublicLimiters(t *testing.T) {
	twRegisterLimiter.reset()
	t.Cleanup(twRegisterLimiter.reset)
	t.Cleanup(inviteInfoLimiter.reset)
	t.Cleanup(inviteAcceptLimiter.reset)
	for i := 0; i < 120; i++ {
		if !twRegisterLimiter.allow("203.0.113.9") {
			t.Fatalf("register hit %d denied", i)
		}
	}
	if twRegisterLimiter.allow("203.0.113.9") {
		t.Fatal("register limiter did not trigger")
	}

	inviteInfoLimiter.reset()
	for i := 0; i < 120; i++ {
		if !inviteInfoLimiter.allow("203.0.113.9") {
			t.Fatalf("invite info hit %d denied", i)
		}
	}
	if inviteInfoLimiter.allow("203.0.113.9") {
		t.Fatal("invite info limiter did not trigger")
	}
}

func TestInviteCodeHas64Bits(t *testing.T) {
	code := generateInviteCode()
	raw := strings.TrimPrefix(code, "brt-")
	raw = strings.ReplaceAll(raw, "-", "")
	if len(raw) != 16 {
		t.Fatalf("invite code %q has %d hex chars, want 16", code, len(raw))
	}
}
