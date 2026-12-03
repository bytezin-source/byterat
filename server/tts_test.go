package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func ttsTest(t *testing.T) (*ConfigStore, *User, *[]string) {
	t.Helper()
	t.Chdir(t.TempDir())
	_ = os.MkdirAll("data", 0o700)
	t.Setenv("VENICE_API_KEY", "tts-key")
	ttsCount = newTtsUsage()
	t.Cleanup(func() { ttsBase = ttsBaseURL })

	store := NewConfigStore(filepath.Join("data", "config.json"))
	var mu sync.Mutex
	var voices []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Voice string `json:"voice"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		voices = append(voices, body.Voice)
		mu.Unlock()
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3audio"))
	}))
	t.Cleanup(srv.Close)
	ttsBase = srv.URL
	return store, &User{ID: "u1", Login: "worker", Role: RoleWorker}, &voices
}

func ttsRequest(u *User, body string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/api/tts", strings.NewReader(body))
	r = r.WithContext(context.WithValue(r.Context(), ctxUserKey{}, u))
	return r
}

func TestTtsVoiceAndLimit(t *testing.T) {
	store, u, voices := ttsTest(t)
	h := handleTts(store)
	w := httptest.NewRecorder()
	h(w, ttsRequest(u, `{"text":"bom dia","voice":"masculina"}`))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("tts = %d %q %s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	if (*voices)[0] != "pm_alex" {
		t.Fatalf("voice = %q", (*voices)[0])
	}
	for i := 1; i < ttsDaily; i++ {
		w = httptest.NewRecorder()
		h(w, ttsRequest(u, `{"text":"bom dia","voice":"feminina"}`))
		if w.Code != http.StatusOK {
			t.Fatalf("call %d = %d", i, w.Code)
		}
	}
	w = httptest.NewRecorder()
	h(w, ttsRequest(u, `{"text":"bom dia"}`))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("sixteenth = %d %s", w.Code, w.Body)
	}
}

func TestTtsWordLimit(t *testing.T) {
	store, u, _ := ttsTest(t)
	h := handleTts(store)
	text := strings.Repeat("palavra ", 51)
	w := httptest.NewRecorder()
	h(w, ttsRequest(u, `{"text":"`+text+`"}`))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "50") {
		t.Fatalf("51 words = %d %s", w.Code, w.Body)
	}
}

func TestTtsStatus(t *testing.T) {
	ttsTest(t)
	u := &User{ID: "u1"}
	ttsCount.Mark(u.ID)
	r := httptest.NewRequest(http.MethodGet, "/api/tts", nil)
	r = r.WithContext(context.WithValue(r.Context(), ctxUserKey{}, u))
	w := httptest.NewRecorder()
	handleTtsStatus()(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"left":14`) {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}
}
