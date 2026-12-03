package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	ttsModel   = "tts-kokoro"
	ttsBaseURL = "https://api.venice.ai/api/v1/audio/speech"
	ttsDaily   = 15
	ttsWords   = 50
)

// ttsBase is a variable so tests can point it at httptest.
var ttsBase = ttsBaseURL

// ttsVoice maps the two public choices to the provider's pt-BR voices.
var ttsVoice = map[string]string{"feminina": "pf_dora", "masculina": "pm_alex"}

// ttsUsage keeps the daily count per user; the date rolls over at local
// midnight and a restart resets it, which is harmless for a soft quota.
type ttsUsage struct {
	mu    sync.Mutex
	day   string
	users map[string]int
}

func newTtsUsage() *ttsUsage {
	return &ttsUsage{day: time.Now().Format("2006-01-02"), users: make(map[string]int)}
}

func (u *ttsUsage) Used(userID string) (int, int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if today := time.Now().Format("2006-01-02"); today != u.day {
		u.day = today
		u.users = make(map[string]int)
	}
	n := u.users[userID]
	return n, ttsDaily - n
}

func (u *ttsUsage) Mark(userID string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.users[userID]++
}

var ttsCount = newTtsUsage()

// registerTtsRoutes mounts the voice tool for every session.
func registerTtsRoutes(mux *http.ServeMux, dep *routeDeps) {
	mux.HandleFunc("GET /api/tts", dep.auth.RequireJSON(handleTtsStatus()))
	mux.HandleFunc("POST /api/tts", dep.auth.RequireJSON(handleTts(dep.store)))
}

type ttsReq struct {
	Text  string `json:"text"`
	Voice string `json:"voice"`
}

func handleTtsStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		used, left := ttsCount.Used(u.ID)
		writeJSON(w, http.StatusOK, map[string]int{"used": used, "left": left, "daily": ttsDaily})
	}
}

func handleTts(store *ConfigStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req ttsReq
		limitBody(w, r, 1<<16)
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		text := strings.TrimSpace(req.Text)
		words := len(strings.Fields(text))
		if words == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "escreva o texto da voz"})
			return
		}
		if words > ttsWords {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("limite de %d palavras (enviou %d)", ttsWords, words)})
			return
		}
		voice, ok := ttsVoice[req.Voice]
		if !ok {
			voice = ttsVoice["feminina"]
		}
		u := userFromCtx(r)
		_, left := ttsCount.Used(u.ID)
		if left <= 0 {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": fmt.Sprintf("limite de %d vozes por dia atingido", ttsDaily)})
			return
		}
		cfg := store.Get()
		key := linaKey(cfg)
		if key == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "chave da voz (Venice) não configurada: use VENICE_API_KEY no .env"})
			return
		}

		audio, err := ttsSpeak(key, voice, text)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "erro da voz: " + err.Error()})
			return
		}
		ttsCount.Mark(u.ID)
		w.Header().Set("Content-Type", "audio/mpeg")
		w.Header().Set("Content-Length", fmt.Sprint(len(audio)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(audio)
	}
}

func ttsSpeak(key, voice, text string) ([]byte, error) {
	body, err := json.Marshal(map[string]string{
		"model": ttsModel, "voice": voice, "input": text, "response_format": "mp3",
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, ttsBase, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return nil, fmt.Errorf("HTTP %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
