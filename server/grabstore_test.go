package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func grabTestStore(t *testing.T) *GrabStore {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0o700); err != nil {
		t.Fatal(err)
	}
	return NewGrabStore()
}

func waitGrabbed(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func pinTexts(recs []PinRecord) string {
	if len(recs) == 0 {
		return ""
	}
	return recs[0].Pin
}

// waitGrabIdle blocks until the ordered writer for the key has drained, so no
// goroutine writes into the directory after t.Chdir restores the cwd.
func waitGrabIdle(t *testing.T, g *GrabStore, uid, kind string) {
	t.Helper()
	q := g.queue(uid, kind)
	waitGrabbed(t, "grab writer idle", func() bool {
		q.mu.Lock()
		defer q.mu.Unlock()
		return !q.running
	})
}

// P1-4: a save blocked in the file writer must not be overtaken by a later
// save, and a delete queued meanwhile must win over both.
func TestGrabStoreSavesAreOrdered(t *testing.T) {
	g := grabTestStore(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	g.write = func(path string, v any) {
		once.Do(func() {
			close(entered)
			<-release
		})
		writeGrabJSON(path, v)
	}

	g.SavePins("uid-1", []PinRecord{{Pin: "A"}})
	<-entered
	g.SavePins("uid-1", []PinRecord{{Pin: "B"}})
	close(release)

	waitGrabbed(t, "ordered save", func() bool {
		return pinTexts(g.LoadPins("uid-1")) == "B"
	})
	if got := pinTexts(g.LoadPins("uid-1")); got != "B" {
		t.Fatalf("persisted pin = %q, want newest B", got)
	}
	waitGrabIdle(t, g, "uid-1", "pins")
}

func TestGrabStoreDeleteRunsAfterPendingSave(t *testing.T) {
	g := grabTestStore(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	g.write = func(path string, v any) {
		once.Do(func() {
			close(entered)
			<-release
		})
		writeGrabJSON(path, v)
	}

	g.SavePins("uid-2", []PinRecord{{Pin: "A"}})
	<-entered
	g.DeleteDevice("uid-2")
	close(release)

	path := grabFilePath("uid-2", "pins")
	waitGrabbed(t, "delete after pending save", func() bool {
		_, err := os.Stat(path)
		return os.IsNotExist(err)
	})
	waitGrabIdle(t, g, "uid-2", "pins")
}

// P1-5: the async writer must not share nested slices with the hub, which
// mutates card balances in place.
func TestSaveBankScrapesDeepCopiesNested(t *testing.T) {
	g := grabTestStore(t)
	recs := []BankScrapeRecord{{
		Pkg:          "bank",
		Accounts:     []BankAccount{{Name: "acc", Balance: "old-acc"}},
		Cards:        []BankCard{{Number: "1", Balance: "old-card"}},
		Transactions: []BankTransaction{{Merchant: "m", Amount: "1"}},
	}}
	g.SaveBankScrapes("uid-3", recs)

	recs[0].Accounts[0].Balance = "new-acc"
	recs[0].Cards[0].Balance = "new-card"
	recs[0].Transactions[0].Amount = "2"

	waitGrabbed(t, "bank scrape save", func() bool {
		return len(g.LoadBankScrapes("uid-3")) == 1
	})
	out := g.LoadBankScrapes("uid-3")
	if out[0].Accounts[0].Balance != "old-acc" || out[0].Cards[0].Balance != "old-card" || out[0].Transactions[0].Amount != "1" {
		t.Fatalf("writer saw later mutations: %+v", out[0])
	}
	waitGrabIdle(t, g, "uid-3", "banksc")
}

func TestBankScrapesAndKeylogAreEncryptedAtRest(t *testing.T) {
	g := grabTestStore(t)
	smsKeyPath = filepath.Join("data", "sms.key")
	t.Cleanup(func() { smsKeyPath = filepath.Join("data", "sms.key") })

	g.SaveBankScrapes("uid-5", []BankScrapeRecord{{Pkg: "bank", Cards: []BankCard{{
		Pan: "4111111111111111", Cvv: "123",
	}}}})
	g.SaveKeylog("uid-5", []KeylogRecord{{Text: "4111111111111111"}})
	waitGrabbed(t, "encrypted bank save", func() bool { return len(g.LoadBankScrapes("uid-5")) == 1 })
	waitGrabIdle(t, g, "uid-5", "banksc")
	waitGrabIdle(t, g, "uid-5", "keylog")

	raw, err := os.ReadFile(grabFilePath("uid-5", "banksc"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[0] != '{' || strings.Contains(string(raw), "4111111111111111") {
		t.Fatalf("bank scrape was not encrypted: %q", raw)
	}
	raw, err = os.ReadFile(grabFilePath("uid-5", "keylog"))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[0] != '{' || strings.Contains(string(raw), "4111111111111111") {
		t.Fatalf("keylog was not encrypted: %q", raw)
	}
	if got := g.LoadKeylog("uid-5"); len(got) != 1 || got[0].Text != "4111111111111111" {
		t.Fatalf("keylog did not round-trip: %+v", got)
	}
}

func TestGrabStoreReadsLegacyPlaintext(t *testing.T) {
	g := grabTestStore(t)
	if err := os.WriteFile(grabFilePath("uid-6", "banksc"), []byte(`[{"pkg":"bank"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := g.LoadBankScrapes("uid-6"); len(got) != 1 {
		t.Fatalf("legacy plaintext not read: %+v", got)
	}
}

func TestSaveBankScrapesConcurrentMutation(t *testing.T) {
	g := grabTestStore(t)
	recs := []BankScrapeRecord{{Pkg: "bank", Cards: []BankCard{{Number: "1"}}}}
	for i := 0; i < 300; i++ {
		recs[0].Cards[0].Balance = fmt.Sprint(i)
		g.SaveBankScrapes("uid-4", recs)
		recs[0].Cards[0].Balance = fmt.Sprint(i) + "-mutated"
		_ = g.LoadBankScrapes("uid-4")
	}
	waitGrabbed(t, "final bank scrape save", func() bool {
		out := g.LoadBankScrapes("uid-4")
		return len(out) == 1 && out[0].Cards[0].Balance == "299"
	})
	waitGrabIdle(t, g, "uid-4", "banksc")
}
