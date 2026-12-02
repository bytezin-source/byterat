package main

import (
	"bufio"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func waitDiagFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return string(data)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("diag file %s was not written", path)
	return ""
}

func TestDiagStoreAppendKeepsOrderAndDedupesSeq(t *testing.T) {
	t.Chdir(t.TempDir())
	store := NewDiagStore()
	store.Append("uid1", "sess", [][]byte{
		[]byte(`{"seq":1,"kind":"a"}`),
		[]byte(`{"seq":2,"kind":"b"}`),
	})
	store.Append("uid1", "sess", [][]byte{
		[]byte(`{"seq":2,"kind":"b-retry"}`),
		[]byte(`{"seq":3,"kind":"c"}`),
	})
	path := filepath.Join(diagDeviceDir("uid1"), "sess.ndjson")
	want := "{\"seq\":1,\"kind\":\"a\"}\n{\"seq\":2,\"kind\":\"b\"}\n{\"seq\":3,\"kind\":\"c\"}\n"
	deadline := time.Now().Add(2 * time.Second)
	var got string
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil && string(data) == want {
			got = string(data)
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got == "" {
		data, _ := os.ReadFile(path)
		got = string(data)
	}
	if got != want {
		t.Fatalf("unexpected lines:\n%s", got)
	}
}

func TestDiagStoreSaveChunkReassembles(t *testing.T) {
	t.Chdir(t.TempDir())
	store := NewDiagStore()
	if _, done, err := store.SaveChunk("uid1", "pull.zip", 0, 2, []byte("abc")); done || err != nil {
		t.Fatal("single chunk must not complete")
	}
	path, done, err := store.SaveChunk("uid1", "pull.zip", 1, 2, []byte("def"))
	if !done || err != nil {
		t.Fatal("second chunk must complete the file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "abcdef" {
		t.Fatalf("got %q", data)
	}
}

func TestDiagSanitizeQueryHidesSecrets(t *testing.T) {
	got := diagSanitizeQuery("uid=abc&token=xyz&session=s1&foo=bar")
	if strings.Contains(got, "xyz") || strings.Contains(got, "s1") {
		t.Fatalf("secret leaked: %s", got)
	}
	if !strings.Contains(got, "uid=abc") || !strings.Contains(got, "foo=bar") {
		t.Fatalf("useful params lost: %s", got)
	}
}

func TestDiagSaveChunkStaysInsideTheDeviceDir(t *testing.T) {
	t.Chdir(t.TempDir())
	store := NewDiagStore()
	path, done, err := store.SaveChunk("uid1", "../escape.zip", 0, 1, []byte("x"))
	if !done || err != nil {
		t.Fatal("chunk was not saved")
	}
	if !strings.HasPrefix(path, diagDeviceDir("uid1")+string(os.PathSeparator)) {
		t.Fatalf("escaped the device dir: %s", path)
	}
	if !strings.HasSuffix(path, "escape.zip") {
		t.Fatalf("name changed: %s", path)
	}
}

func TestDiagRouteQueuesCommand(t *testing.T) {
	deps, mux := roleTestDeps(t)
	_, token := roleUser(t, deps.auth, RoleOwner)
	deps.hub.devices["dev1"] = &Device{Uid: "dev1"}

	code := doRole(t, mux, token, "POST", "/api/diag",
		`{"device_id":"dev1","action":"mark","label":"itau_login"}`)
	if code != 200 {
		t.Fatalf("status %d", code)
	}
	deps.hub.mu.Lock()
	queued := deps.hub.pending["dev1"]
	deps.hub.mu.Unlock()
	if len(queued) != 1 {
		t.Fatalf("expected one queued command, got %d", len(queued))
	}
	var cmd map[string]any
	if err := json.Unmarshal(queued[0], &cmd); err != nil {
		t.Fatal(err)
	}
	if cmd["action"] != "diag_mark" || cmd["label"] != "itau_login" {
		t.Fatalf("unexpected command: %v", cmd)
	}
}

func TestDiagRouteRejectsBadActionAndUnknownDevice(t *testing.T) {
	deps, mux := roleTestDeps(t)
	_, token := roleUser(t, deps.auth, RoleOwner)
	deps.hub.devices["dev1"] = &Device{Uid: "dev1"}

	if code := doRole(t, mux, token, "POST", "/api/diag",
		`{"device_id":"dev1","action":"nope"}`); code != 400 {
		t.Fatalf("bad action: status %d", code)
	}
	if code := doRole(t, mux, token, "POST", "/api/diag",
		`{"device_id":"ghost","action":"on"}`); code != 404 {
		t.Fatalf("unknown device: status %d", code)
	}
}

type hijackRecorder struct {
	http.ResponseWriter
	hijacked bool
}

func (h *hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h.hijacked = true
	return nil, nil, nil
}

func TestStatusWriterKeepsHijack(t *testing.T) {
	rec := &hijackRecorder{ResponseWriter: httptest.NewRecorder()}
	sw := &statusWriter{ResponseWriter: rec, status: http.StatusOK}
	if _, _, err := sw.Hijack(); err != nil {
		t.Fatal(err)
	}
	if !rec.hijacked {
		t.Fatal("statusWriter did not forward Hijack")
	}
}

func TestTrimLabelIsRuneSafe(t *testing.T) {
	got := trimLabel(strings.Repeat("á", 200))
	if len([]rune(got)) != 120 || !utf8.ValidString(got) {
		t.Fatalf("trimLabel cut a rune: runes=%d valid=%v", len([]rune(got)), utf8.ValidString(got))
	}
	if trimLabel("   ") != "" {
		t.Fatal("blank label survived")
	}
}

func TestWriteDiagLineAppendsAndReportsFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.ndjson")
	if err := writeDiagLine(path, []byte(`{"seq":1}`)); err != nil {
		t.Fatal(err)
	}
	if got := waitDiagFile(t, path); got != "{\"seq\":1}\n" {
		t.Fatalf("written = %q", got)
	}

	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeDiagLine(filepath.Join(blocker, "x.ndjson"), []byte(`{}`)); err == nil {
		t.Fatal("mkdir below a regular file must fail")
	}
}

func TestDiagStatsCountQueueDrops(t *testing.T) {
	d := NewDiagStore()
	d.queues["uid"] = &diagQueue{ch: make(chan diagLine, 1)}
	d.Append("uid", "s", [][]byte{[]byte(`{"seq":1}`), []byte(`{"seq":2}`)})
	dropped, failed := d.Stats("uid")
	if dropped != 1 || failed != 0 {
		t.Fatalf("dropped=%d failed=%d", dropped, failed)
	}
	if a, b := d.Stats("missing"); a != 0 || b != 0 {
		t.Fatalf("missing stats = %d/%d", a, b)
	}
}

func TestSnapshotCarriesDiagLosses(t *testing.T) {
	h := minimalHub("uid-1")
	h.devices["uid-1"].Uid = "uid-1"
	h.diagStore = NewDiagStore()
	q := &diagQueue{ch: make(chan diagLine, 1)}
	q.dropped.Add(2)
	q.failed.Add(3)
	h.diagStore.queues["uid-1"] = q

	msg := h.snapshotForUserLocked(&User{ID: "u", Role: RoleOwner})
	if len(msg.List) != 1 {
		t.Fatalf("rows = %d", len(msg.List))
	}
	if msg.List[0].DiagDropped != 2 || msg.List[0].DiagFailed != 3 {
		t.Fatalf("dropped=%d failed=%d", msg.List[0].DiagDropped, msg.List[0].DiagFailed)
	}
}

func TestDiagSafeCapsLongSessionNames(t *testing.T) {
	got := diagSafe(strings.Repeat("s", 300), "session")
	if len(got) > 96 {
		t.Fatalf("len = %d", len(got))
	}
	got = diagSafe(strings.Repeat("á", 60), "session")
	if !utf8.ValidString(got) || len(got) > 96 {
		t.Fatalf("invalid cut: %q", got)
	}
}

func TestSaveChunkReportsWriteFailure(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("data", "diag", "uid1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("data", "diag", "uid1", "sub"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, done, err := NewDiagStore().SaveChunk("uid1", "sub/pull.zip", 0, 1, []byte("x")); !done || err == nil {
		t.Fatalf("done=%v err=%v", done, err)
	}
}
