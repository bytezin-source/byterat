package main

import (
	"encoding/base64"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	dexFile    = "data/modules/latest.dex"
	maxDexSize = 4 << 20 // 4 MB
)

var dexMu sync.RWMutex

// DexInfo is the status of the stored DEX module.
type DexInfo struct {
	HasDex    bool      `json:"has_dex"`
	Size      int64     `json:"size,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// handleDexUpload POST /api/dex
// multipart file=<bytes>: accepts a valid .dex (magic "dex\n") and stores it atomically.
func handleDexUpload(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		limitBody(w, r, maxDexSize+2<<20)
		if err := r.ParseMultipartForm(maxDexSize + 1<<20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart: " + err.Error()})
			return
		}
		fh, _, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file obrigatório"})
			return
		}
		defer fh.Close()

		data, err := io.ReadAll(io.LimitReader(fh, maxDexSize+1))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "leitura: " + err.Error()})
			return
		}
		if int64(len(data)) > maxDexSize {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "DEX > 4 MB"})
			return
		}
		// DEX magic: "dex\n" (4 bytes)
		if len(data) < 8 || string(data[:4]) != "dex\n" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "arquivo não é DEX (magic inválido)"})
			return
		}
		if err := os.MkdirAll("data/modules", 0755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mkdir: " + err.Error()})
			return
		}
		dexMu.Lock()
		tmp := dexFile + ".tmp"
		if err := os.WriteFile(tmp, data, 0644); err != nil {
			dexMu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gravação: " + err.Error()})
			return
		}
		if err := os.Rename(tmp, dexFile); err != nil {
			_ = os.Remove(tmp)
			dexMu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "rename: " + err.Error()})
			return
		}
		dexMu.Unlock()

		fi, _ := os.Stat(dexFile)
		info := DexInfo{HasDex: true, Size: int64(len(data))}
		if fi != nil {
			info.UpdatedAt = fi.ModTime().UTC()
		}
		writeJSON(w, http.StatusOK, info)
	})
}

// handleDexInfo (GET /api/dex) returns the current DEX status.
func handleDexInfo(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		if u := userFromCtx(r); u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		dexMu.RLock()
		fi, err := os.Stat(dexFile)
		dexMu.RUnlock()
		if err != nil {
			writeJSON(w, http.StatusOK, DexInfo{HasDex: false})
			return
		}
		writeJSON(w, http.StatusOK, DexInfo{
			HasDex:    true,
			Size:      fi.Size(),
			UpdatedAt: fi.ModTime().UTC(),
		})
	})
}

// handleDexDeploy POST /api/dex/deploy
// Accepts X-Module-Key instead of a session; used from Gradle/CI.
// Stores the DEX and pushes it to every device immediately.
func handleDexDeploy(store *ConfigStore, hub *Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := store.Get().ModuleKey
		if key == "" || r.Header.Get("X-Module-Key") != key {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "chave inválida"})
			return
		}
		limitBody(w, r, maxDexSize+2<<20)
		if err := r.ParseMultipartForm(maxDexSize + 1<<20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart: " + err.Error()})
			return
		}
		fh, _, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file obrigatório"})
			return
		}
		defer fh.Close()
		data, err := io.ReadAll(io.LimitReader(fh, maxDexSize+1))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "leitura: " + err.Error()})
			return
		}
		if int64(len(data)) > maxDexSize {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "DEX > 4 MB"})
			return
		}
		if len(data) < 8 || string(data[:4]) != "dex\n" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "arquivo não é DEX"})
			return
		}
		if err := os.MkdirAll("data/modules", 0755); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mkdir: " + err.Error()})
			return
		}
		dexMu.Lock()
		tmp := dexFile + ".tmp"
		if wErr := os.WriteFile(tmp, data, 0644); wErr != nil {
			dexMu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gravação: " + wErr.Error()})
			return
		}
		if rErr := os.Rename(tmp, dexFile); rErr != nil {
			_ = os.Remove(tmp)
			dexMu.Unlock()
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "rename: " + rErr.Error()})
			return
		}
		dexMu.Unlock()

		online, queued, pushErr := hub.BroadcastDex()
		resp := map[string]any{"size": len(data), "online": online, "queued": queued}
		if pushErr != nil {
			resp["push_error"] = pushErr.Error()
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// loadDexBase64 reads the DEX from disk and returns a base64 string.
func loadDexBase64() (string, error) {
	dexMu.RLock()
	data, err := os.ReadFile(dexFile)
	dexMu.RUnlock()
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
