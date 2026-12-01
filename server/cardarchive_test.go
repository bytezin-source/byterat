package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCardArchiveEncryptsAndMergesByHash(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	smsKeyPath = filepath.Join("data", "sms.key")
	t.Cleanup(func() { smsKeyPath = filepath.Join("data", "sms.key") })

	a := NewCardArchive()
	a.Upsert("uid1", CardRecord{
		At: "2026-12-01T10:00:00Z", Pkg: "com.itau", Pan: "4111111111111111",
		Masked: "411111******1111", Last4: "1111", Hash: sha256Hex("4111111111111111"),
	})
	a.Upsert("uid1", CardRecord{
		At: "2026-12-01T10:01:00Z", Pkg: "com.itau", Cvv: "123", Expiry: "12/34",
		Hash: sha256Hex("4111111111111111"),
	})

	recs := a.Load("uid1")
	if len(recs) != 1 {
		t.Fatalf("expected one merged card, got %d", len(recs))
	}
	if recs[0].Cvv != "123" || recs[0].Expiry != "12/34" || recs[0].Pan == "" {
		t.Fatalf("merge lost fields: %+v", recs[0])
	}

	raw, err := os.ReadFile(cardsFile("uid1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		t.Fatalf("file is not an encrypted envelope: %q", raw[:min(len(raw), 8)])
	}
	if strings.Contains(string(raw), "4111111111111111") {
		t.Fatal("PAN leaked in plaintext to disk")
	}
}

func TestCardArchivePromotesMaskedCapture(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	smsKeyPath = filepath.Join("data", "sms.key")
	a := NewCardArchive()
	a.Upsert("uid1", CardRecord{
		At: "x", Pkg: "com.itau", Masked: "411111******1111", Last4: "1111", Partial: true,
	})
	a.Upsert("uid1", CardRecord{
		At: "y", Pkg: "com.itau", Pan: "4111111111111111", Masked: "411111******1111",
		Last4: "1111", Hash: sha256Hex("4111111111111111"),
	})
	recs := a.Load("uid1")
	if len(recs) != 1 {
		t.Fatalf("expected one promoted card, got %d", len(recs))
	}
	if recs[0].Pan != "4111111111111111" || recs[0].Partial || recs[0].Hash != sha256Hex("4111111111111111") {
		t.Fatalf("partial was not promoted: %+v", recs[0])
	}
}

func TestCardArchiveMergesLateMaskedCapture(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	smsKeyPath = filepath.Join("data", "sms.key")
	a := NewCardArchive()
	a.Upsert("uid1", CardRecord{
		At: "y", Pkg: "com.itau", Pan: "4111111111111111", Masked: "411111******1111",
		Last4: "1111", Hash: sha256Hex("4111111111111111"),
	})
	a.Upsert("uid1", CardRecord{
		At: "z", Pkg: "com.itau", Masked: "411111******1111", Last4: "1111",
		Partial: true, Cvv: "999",
	})
	recs := a.Load("uid1")
	if len(recs) != 1 {
		t.Fatalf("masked duplicate was archived: %d cards", len(recs))
	}
	if recs[0].Partial || recs[0].Cvv != "999" || recs[0].Pan == "" {
		t.Fatalf("late partial did not merge: %+v", recs[0])
	}
}

func TestCardArchiveLoadReturnsCopy(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	a := NewCardArchive()
	a.Upsert("uid1", CardRecord{At: "x", Pkg: "com.itau", Pan: "4111111111111111", Hash: "h"})
	snap := a.Load("uid1")
	a.Upsert("uid1", CardRecord{At: "y", Pkg: "com.itau", Hash: "h"})
	if snap[0].At != "x" {
		t.Fatalf("snapshot shares the cached slice: At = %q", snap[0].At)
	}
	if a.Load("uid1")[0].At != "y" {
		t.Fatal("archive did not update")
	}
}

func TestCardArchiveDedupesPartialByLast4(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	a := NewCardArchive()
	a.Upsert("uid1", CardRecord{At: "x", Pkg: "com.itau", Masked: "1111", Last4: "1111", Partial: true})
	a.Upsert("uid1", CardRecord{At: "y", Pkg: "com.itau", Masked: "1111", Last4: "1111", Partial: true})
	if got := len(a.Load("uid1")); got != 1 {
		t.Fatalf("expected one partial card, got %d", got)
	}
}

func TestSameCardNumberMatchesMaskedPrefix(t *testing.T) {
	if !sameCardNumber("4111******1111", "411111******1111") {
		t.Fatal("short BIN did not match the full masked number")
	}
	if sameCardNumber("4111******1111", "555511******1111") {
		t.Fatal("different BINs matched")
	}
	if sameCardNumber("4111******1111", "411111******2222") {
		t.Fatal("different last4 matched")
	}
	if got := cardLast4("", "411111******1111"); got != "1111" {
		t.Fatalf("cardLast4 from masked = %q", got)
	}
}
