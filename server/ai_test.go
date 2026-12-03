package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// resetAiAnalysis clears the marker under the hub lock; the device saver
// marshals the same field from a goroutine.
func resetAiAnalysis(hub *Hub) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if d := hub.devices["dev"]; d != nil {
		d.AiAnalysis = ""
	}
}

func linaTest(t *testing.T, role string, noLimit bool) (*Hub, *ConfigStore, *User, *int32) {
	t.Helper()
	t.Chdir(t.TempDir())
	_ = os.MkdirAll("data", 0o700)
	t.Setenv("VENICE_API_KEY", "test-key")
	linaCalls = newLinaLimiter()
	t.Cleanup(func() { veniceBase = linaURL })

	store := NewConfigStore(filepath.Join("data", "config.json"))
	cfg := store.Get()
	cfg.PublicURL = "http://panel.example"
	cfg.AiNoLimit = noLimit
	if err := store.Update(cfg); err != nil {
		t.Fatal(err)
	}
	hub := NewHub(nil, nil, nil, nil, nil, nil, nil, NewDebugStore(), nil, nil)
	hub.mu.Lock()
	hub.devices["dev"] = &Device{Name: "Aparelho"}
	hub.mu.Unlock()
	u := &User{ID: "u1", Login: "worker", Role: role}

	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		if r.URL.Path != "/" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Errorf("auth = %q", got)
		}
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) < 2 || body.Messages[0].Role != "system" || !strings.Contains(body.Messages[0].Content, "Lina") {
			t.Errorf("missing Lina identity: %+v", body.Messages)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"resposta da lina"}}]}`))
	}))
	t.Cleanup(srv.Close)
	veniceBase = srv.URL
	return hub, store, u, &calls
}

func linaRequest(u *User, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/ai_analyze", strings.NewReader(body))
	return r.WithContext(context.WithValue(r.Context(), ctxUserKey{}, u))
}

func TestLinaAnalyzeUsesProviderAndCaches(t *testing.T) {
	hub, store, u, calls := linaTest(t, RoleWorker, false)
	h := handleAiAnalyze(hub, NewSmsArchive(), store)

	w := httptest.NewRecorder()
	h(w, linaRequest(u, `{"uid":"dev"}`))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "resposta da lina") {
		t.Fatalf("analyze = %d %s", w.Code, w.Body)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("provider calls = %d", *calls)
	}
	w = httptest.NewRecorder()
	h(w, linaRequest(u, `{"uid":"dev"}`))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Cached") {
		t.Fatalf("cached = %d %s", w.Code, w.Body)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("cache called provider: %d", *calls)
	}
}

func TestLinaHourLimitAndBypasses(t *testing.T) {
	hub, store, worker, _ := linaTest(t, RoleWorker, false)
	h := handleAiAnalyze(hub, NewSmsArchive(), store)
	w := httptest.NewRecorder()
	h(w, linaRequest(worker, `{"uid":"dev"}`))
	if w.Code != http.StatusOK {
		t.Fatalf("first = %d %s", w.Code, w.Body)
	}
	resetAiAnalysis(hub)
	w = httptest.NewRecorder()
	h(w, linaRequest(worker, `{"uid":"dev"}`))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second = %d %s", w.Code, w.Body)
	}

	owner := &User{ID: "owner", Login: "owner", Role: RoleOwner}
	resetAiAnalysis(hub)
	for i := 0; i < 2; i++ {
		w = httptest.NewRecorder()
		h(w, linaRequest(owner, `{"uid":"dev"}`))
		if w.Code != http.StatusOK {
			t.Fatalf("owner call %d = %d", i, w.Code)
		}
		resetAiAnalysis(hub)
	}
}

func TestLinaTestFlagSkipsLimit(t *testing.T) {
	hub, store, worker, _ := linaTest(t, RoleWorker, true)
	h := handleAiAnalyze(hub, NewSmsArchive(), store)
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h(w, linaRequest(worker, `{"uid":"dev"}`))
		if w.Code != http.StatusOK {
			t.Fatalf("call %d = %d %s", i, w.Code, w.Body)
		}
		resetAiAnalysis(hub)
	}
}

func TestLinaMissingKey(t *testing.T) {
	hub, store, u, _ := linaTest(t, RoleWorker, false)
	t.Setenv("VENICE_API_KEY", "")
	h := handleAiAnalyze(hub, NewSmsArchive(), store)
	w := httptest.NewRecorder()
	h(w, linaRequest(u, `{"uid":"dev"}`))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "VENICE_API_KEY") {
		t.Fatalf("missing key = %d %s", w.Code, w.Body)
	}
}

func TestLinaTrafficUsesProvider(t *testing.T) {
	_, store, u, calls := linaTest(t, RoleWorker, false)
	h := handleAiTrafficSuggest(store)
	w := httptest.NewRecorder()
	h(w, linaRequest(u, `{"name":"Mae","msgs":[{"dir":"in","body":"oi"}]}`))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "resposta da lina") {
		t.Fatalf("traffic = %d %s", w.Code, w.Body)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("provider calls = %d", *calls)
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out["text"] != "resposta da lina" {
		t.Fatalf("body = %s", w.Body)
	}
}
