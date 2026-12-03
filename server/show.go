package main

import (
	"bytes"
	"encoding/json"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Avatars are public-ish profile pictures: they are served to any logged-in
// user because the Show card embeds them. 2 MB is enough for a phone photo and
// small enough to keep data/ cheap.
const (
	avatarMaxBytes = 2 << 20
	avatarDir      = "data/avatars"
)

// avatarExt sniffs the magic bytes; only PNG and JPEG are accepted, regardless
// of the filename or the browser-provided part headers.
func avatarExt(data []byte) (string, bool) {
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png", true
	case "image/jpeg":
		return ".jpg", true
	}
	return "", false
}

// findAvatar returns the stored file for a user. Extensions are fixed, so an
// ID cannot escape the directory.
func findAvatar(id string) (string, bool) {
	for _, ext := range []string{".png", ".jpg"} {
		p := filepath.Join(avatarDir, id+ext)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p, true
		}
	}
	return "", false
}

// avatarURLFor builds the served URL with a modtime cache buster.
func avatarURLFor(id string) string {
	p, ok := findAvatar(id)
	if !ok {
		return ""
	}
	st, err := os.Stat(p)
	if err != nil {
		return "/api/avatars/" + id
	}
	return "/api/avatars/" + id + "?v=" + itoa64(st.ModTime().UnixNano())
}

// removeAvatar deletes both possible files (used on user delete and replace).
func removeAvatar(id string) {
	for _, ext := range []string{".png", ".jpg"} {
		_ = os.Remove(filepath.Join(avatarDir, id+ext))
	}
}

// storeAvatar writes to a unique temp then renames, so a failed upload keeps
// the previous image until the rename succeeds.
func storeAvatar(id string, data []byte, ext string) error {
	if err := os.MkdirAll(avatarDir, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(avatarDir, "avatar-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	removeAvatar(id)
	if err := os.Rename(tmpName, filepath.Join(avatarDir, id+ext)); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// handleUpdateProfile stores the self-service fields. Nick keeps the current
// value when omitted, so the panel can PATCH only the amount.
func handleUpdateProfile(auth *AuthStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		var req struct {
			Nick        string  `json:"nick"`
			Phrase      string  `json:"phrase"`
			Currency    *string `json:"currency"`
			AmountCents *int64  `json:"amount_cents"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		amount := u.Amount
		if req.AmountCents != nil {
			amount = *req.AmountCents
		}
		currency := u.Currency
		if req.Currency != nil {
			currency = *req.Currency
		}
		oldNick := u.Nick
		if err := auth.UpdateProfile(u.ID, req.Nick, req.Phrase, currency, amount); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		updated, ok := auth.GetByID(u.ID)
		if ok && hub != nil && updated.Nick != oldNick {
			hub.RenameWorker(oldNick, updated.Nick)
		}
		if !ok {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "usuário sumiu"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"nick":         updated.Nick,
			"phrase":       updated.Phrase,
			"amount_cents": updated.Amount,
			"currency":     updated.Currency,
			"avatar":       updated.Avatar,
		})
	})
}

// handleAvatarUpload replaces the caller avatar after sniffing and decoding the
// image. A decode check rejects a valid magic header with a truncated body.
func handleAvatarUpload(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		// Bound the multipart envelope so a huge body is not spooled first.
		r.Body = http.MaxBytesReader(w, r.Body, avatarMaxBytes+(1<<20))
		file, _, err := r.FormFile("avatar")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "envie o campo avatar"})
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, avatarMaxBytes+1))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "falha ao ler a imagem"})
			return
		}
		if len(data) > avatarMaxBytes {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "imagem acima de 2 MB"})
			return
		}
		ext, ok := avatarExt(data)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "use PNG ou JPEG"})
			return
		}
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "imagem inválida"})
			return
		}
		if err := storeAvatar(u.ID, data, ext); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "falha ao salvar"})
			return
		}
		name := u.ID + ext
		auth.SetAvatar(u.ID, name)
		writeJSON(w, http.StatusOK, map[string]string{"avatar": name})
	})
}

// presetAvatars are the six first-login rat choices. They ship as static
// assets and are copied into data/avatars so a later upload replaces them the
// same way a custom photo would.
var presetAvatars = []string{"rat-1.png", "rat-2.png", "rat-3.png", "rat-4.png", "rat-5.png", "rat-6.png"}

func handlePresetAvatar(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		allowed := false
		for _, name := range presetAvatars {
			if req.Name == name {
				allowed = true
				break
			}
		}
		if !allowed {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "avatar não encontrado"})
			return
		}
		data, err := staticFS.ReadFile("static/assets/" + req.Name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "avatar não encontrado"})
			return
		}
		ext, ok := avatarExt(data)
		if !ok {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "avatar inválido"})
			return
		}
		if err := storeAvatar(u.ID, data, ext); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "falha ao salvar"})
			return
		}
		name := u.ID + ext
		auth.SetAvatar(u.ID, name)
		writeJSON(w, http.StatusOK, map[string]string{"avatar": name})
	})
}

// handleAvatar serves a profile picture. The version query busts the browser
// cache when the user replaces the image.
func handleAvatar(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == "" || strings.ContainsAny(id, `/\`) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "avatar não encontrado"})
			return
		}
		p, ok := findAvatar(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "avatar não encontrado"})
			return
		}
		w.Header().Set("Cache-Control", "private, max-age=300")
		http.ServeFile(w, r, p)
	})
}

// handleShowStats aggregates non-secret data for the share card. Workers see
// only the devices with their nick; owner/admin/vbiver see every visible
// device. Bank names come from a fixed label catalog, never from captured text.
func handleShowStats(auth *AuthStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role == RoleTrafer {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		counts := map[string]int{}
		total, online, withBank := 0, 0, 0
		countDevice := func(d *Device) {
			if !hub.deviceVisibleLocked(u, d.Uid) {
				return
			}
			total++
			if d.Online {
				online++
			}
			seen := map[string]bool{}
			for _, b := range d.Banks {
				if b == "" || seen[b] {
					continue
				}
				seen[b] = true
				counts[b]++
			}
			if len(seen) > 0 {
				withBank++
			}
		}
		hub.mu.Lock()
		for _, d := range hub.devices {
			countDevice(d)
		}
		for _, d := range hub.remoteDevices {
			countDevice(d)
		}
		hub.mu.Unlock()

		type bankCount struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		}
		banks := make([]bankCount, 0, len(counts))
		for name, n := range counts {
			banks = append(banks, bankCount{Name: name, Count: n})
		}
		sort.Slice(banks, func(i, j int) bool {
			if banks[i].Count != banks[j].Count {
				return banks[i].Count > banks[j].Count
			}
			return banks[i].Name < banks[j].Name
		})
		if len(banks) > 5 {
			banks = banks[:5]
		}
		most := ""
		if len(banks) > 0 {
			most = banks[0].Name
		}
		avatar := avatarURLFor(u.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"nick":              u.Nick,
			"phrase":            u.Phrase,
			"amount_cents":      u.Amount,
			"currency":          u.Currency,
			"avatar":            avatar,
			"devices_total":     total,
			"devices_online":    online,
			"devices_with_bank": withBank,
			"most_common_bank":  most,
			"banks":             banks,
			"generated_at":      time.Now().Unix(),
		})
	})
}

// itoa64 avoids importing strconv in every small helper caller.
func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
