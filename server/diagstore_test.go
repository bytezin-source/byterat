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
	if _, ok := store.SaveChunk("uid1", "pull.zip", 0, 2, []byte("abc")); ok {
		t.Fatal("single chunk must not complete")
	}
	path, ok := store.SaveChunk("uid1", "pull.zip", 1, 2, []byte("def"))
	if !ok {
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
	path, ok := store.SaveChunk("uid1", "../escape.zip", 0, 1, []byte("x"))
	if !ok {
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
