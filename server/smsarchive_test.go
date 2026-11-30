package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// smsTestMu serializes tests that repoint the package-level smsKeyPath and
// change the working directory (smsFile is relative to data/).
var smsTestMu sync.Mutex

func smsTestArchive(t *testing.T) *SmsArchive {
	t.Helper()
	smsTestMu.Lock()
	t.Cleanup(smsTestMu.Unlock)

	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("data", 0700); err != nil {
		t.Fatal(err)
	}
	old := smsKeyPath
	smsKeyPath = filepath.Join("data", "sms.key")
	t.Cleanup(func() { smsKeyPath = old })
	return NewSmsArchive()
}

func TestSmsArchiveEncryptedRoundTrip(t *testing.T) {
	a := smsTestArchive(t)
	uid := "uid-roundtrip"
	rec := SmsRecord{
		At:    "2026-11-30T12:00:00Z",
		RxAt:  "2026-11-30T11:59:58Z",
		Event: "sms_device",
		From:  "+5511999999999",
		Text:  "texto-secreto-do-arquivo",
		MsgID: "42",
	}

	a.Append(uid, rec)
	got := a.Load(uid)
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].Text != rec.Text || got[0].RxAt != rec.RxAt || got[0].MsgID != rec.MsgID {
		t.Fatalf("round-trip mismatch: %+v", got[0])
	}

	raw, err := os.ReadFile(smsFile(uid))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[0] != '{' {
		t.Fatalf("on-disk file is not an envelope: %q", raw[:min(len(raw), 16)])
	}
	if bytes.Contains(raw, []byte(rec.Text)) {
		t.Fatal("on-disk file contains plaintext")
	}
	assertMode(t, smsFile(uid), 0600)
	assertMode(t, smsKeyPath, 0600)
}

func TestSmsArchiveLegacyPlaintextMigrates(t *testing.T) {
	a := smsTestArchive(t)
	uid := "uid-legacy"
	legacy := []SmsRecord{{
		At:    "2026-11-01T10:00:00Z",
		Event: "sms_in",
		From:  "Banco",
		Text:  "legado-em-texto-claro-distinto",
	}}
	plain, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(smsFile(uid), plain, 0600); err != nil {
		t.Fatal(err)
	}

	got := a.Load(uid)
	if len(got) != 1 || got[0].Text != legacy[0].Text {
		t.Fatalf("legacy load = %+v", got)
	}

	a.Append(uid, SmsRecord{At: "2026-11-02T10:00:00Z", Event: "sms_in", Text: "novo"})
	raw, err := os.ReadFile(smsFile(uid))
	if err != nil {
		t.Fatal(err)
	}
	if raw[0] != '{' {
		t.Fatalf("file was not rewritten encrypted: %q", raw[:min(len(raw), 16)])
	}
	if bytes.Contains(raw, []byte(legacy[0].Text)) {
		t.Fatal("migrated file still contains the legacy plaintext")
	}
	if got := a.Load(uid); len(got) != 2 {
		t.Fatalf("len after migration = %d, want 2", len(got))
	}
}

func TestSmsArchiveWrongKey(t *testing.T) {
	a := smsTestArchive(t)
	uid := "uid-wrong-key"
	a.Append(uid, SmsRecord{At: "2026-11-30T12:00:00Z", Event: "sms_in", Text: "segredo"})
	original, err := os.ReadFile(smsFile(uid))
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(smsKeyPath, make([]byte, smsKeySize), 0600); err != nil {
		t.Fatal(err)
	}
	if got := a.Load(uid); len(got) != 0 {
		t.Fatalf("wrong key load = %+v, want empty", got)
	}
	// The unreadable ciphertext must be preserved, not overwritten by Append.
	a.Append(uid, SmsRecord{At: "2026-11-30T13:00:00Z", Event: "sms_in", Text: "apos-troca"})
	if got := a.Load(uid); len(got) != 1 || got[0].Text != "apos-troca" {
		t.Fatalf("after rewrite = %+v", got)
	}
	quarantined, err := filepath.Glob(smsFile(uid) + ".corrupt-*")
	if err != nil || len(quarantined) != 1 {
		t.Fatalf("quarantine files = %v (%v), want 1", quarantined, err)
	}
	kept, err := os.ReadFile(quarantined[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(kept, original) {
		t.Fatal("quarantine does not hold the original ciphertext")
	}
}

func TestSmsArchiveZeroLengthKeyRegenerates(t *testing.T) {
	a := smsTestArchive(t)
	uid := "uid-zero-key"
	a.Append(uid, SmsRecord{At: "2026-11-30T12:00:00Z", Event: "sms_in", Text: "antes"})

	if err := os.WriteFile(smsKeyPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	a.Append(uid, SmsRecord{At: "2026-11-30T13:00:00Z", Event: "sms_in", Text: "depois"})

	key, err := readSmsKey()
	if err != nil || len(key) != smsKeySize {
		t.Fatalf("key not regenerated: %v (len %d)", err, len(key))
	}
	if keys, _ := filepath.Glob(smsKeyPath + ".corrupt-*"); len(keys) != 1 {
		t.Fatalf("bad key not quarantined: %v", keys)
	}
	// Restart: a fresh archive must still read the new record.
	a2 := NewSmsArchive()
	if got := a2.Load(uid); len(got) != 1 || got[0].Text != "depois" {
		t.Fatalf("after restart = %+v", got)
	}
}

func TestSmsArchiveDeleteDevice(t *testing.T) {
	a := smsTestArchive(t)
	uid := "uid-delete"
	a.Append(uid, SmsRecord{At: "2026-11-30T12:00:00Z", Event: "sms_in", Text: "x"})
	if _, err := os.Stat(smsFile(uid)); err != nil {
		t.Fatal(err)
	}

	a.DeleteDevice(uid)
	if _, err := os.Stat(smsFile(uid)); !os.IsNotExist(err) {
		t.Fatalf("archive still exists: %v", err)
	}
	if got := a.Load(uid); len(got) != 0 {
		t.Fatalf("load after delete = %+v", got)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != want {
		t.Fatalf("%s mode = %o, want %o", path, info.Mode().Perm(), want)
	}
}
