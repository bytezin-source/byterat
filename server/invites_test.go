package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInviteStore(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "invites.json")

	store := NewInviteStore(testFile)

	// Create invite
	inv, err := store.CreateInvite(RoleWorker, "default", "Convite de teste", 1, 7, "owner_test")
	if err != nil {
		t.Fatalf("CreateInvite failed: %v", err)
	}
	if inv.Code == "" || inv.Role != RoleWorker || inv.Theme != "default" || inv.MaxUses != 1 {
		t.Fatalf("Invalid invite fields: %+v", inv)
	}

	// Validate invite
	validInv, err := store.ValidateInvite(inv.Code)
	if err != nil {
		t.Fatalf("ValidateInvite failed: %v", err)
	}
	if validInv.Code != inv.Code {
		t.Fatalf("Expected code %s, got %s", inv.Code, validInv.Code)
	}

	// Use invite
	if err := store.UseInvite(inv.Code); err != nil {
		t.Fatalf("UseInvite failed: %v", err)
	}

	// After 1 use (max 1), should fail validation
	_, err = store.ValidateInvite(inv.Code)
	if err == nil {
		t.Fatalf("Expected validation error for exhausted invite, got nil")
	}

	// List invites
	list := store.ListInvites()
	if len(list) != 1 {
		t.Fatalf("Expected 1 invite in list, got %d", len(list))
	}

	// Delete invite
	if err := store.DeleteInvite(inv.Code); err != nil {
		t.Fatalf("DeleteInvite failed: %v", err)
	}
	if len(store.ListInvites()) != 0 {
		t.Fatalf("Expected 0 invites after delete")
	}
}

func TestInviteExpiration(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "invites.json")

	store := NewInviteStore(testFile)
	inv, err := store.CreateInvite(RoleVbiver, "skeet", "Expired invite", 10, 1, "owner_test")
	if err != nil {
		t.Fatalf("CreateInvite failed: %v", err)
	}

	// Manually set past expiration
	store.mu.Lock()
	store.byCode[strings.ToUpper(inv.Code)].ExpiresAt = time.Now().Unix() - 100
	store.mu.Unlock()

	_, err = store.ValidateInvite(inv.Code)
	if err == nil {
		t.Fatalf("Expected error for expired invite, got nil")
	}
}

func TestConsumeInviteConcurrent(t *testing.T) {
	testFile := filepath.Join(t.TempDir(), "invites.json")
	store := NewInviteStore(testFile)
	inv, err := store.CreateInvite(RoleAdmin, "crimson", "one use", 1, 1, "owner")
	if err != nil {
		t.Fatal(err)
	}
	const workers = 16
	ok := make(chan bool, workers)
	for i := 0; i < workers; i++ {
		go func() {
			_, err := store.ConsumeInvite(inv.Code)
			ok <- err == nil
		}()
	}
	used := 0
	for i := 0; i < workers; i++ {
		if <-ok {
			used++
		}
	}
	if used != 1 {
		t.Fatalf("max_uses=1 consumed %d times", used)
	}
}
