package main

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxBlobBytes = 25 << 20 // 25 MB
	maxBlobs     = 20
)

var blobContentTypes = map[string]string{
	".mp3":  "audio/mpeg",
	".m4a":  "audio/mp4",
	".aac":  "audio/aac",
	".ogg":  "audio/ogg",
	".oga":  "audio/ogg",
	".opus": "audio/ogg",
	".wav":  "audio/wav",
	".flac": "audio/flac",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".gif":  "image/gif",
	".bmp":  "image/bmp",
}

func sanitizeBlobExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) < 2 || len(ext) > 6 {
		return ".bin"
	}
	for _, r := range ext[1:] {
		if r < 'a' || r > 'z' {
			return ".bin"
		}
	}
	return ext
}

// extForContentType maps the sniffed MIME to the canonical extension and
// rejects anything that is not a supported image/audio type.
func extForContentType(ct string) string {
	switch strings.SplitN(ct, ";", 2)[0] {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "image/bmp":
		return ".bmp"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "audio/aac":
		return ".aac"
	case "audio/ogg":
		return ".ogg"
	case "audio/wave", "audio/wav", "audio/x-wav":
		return ".wav"
	case "audio/flac", "audio/x-flac":
		return ".flac"
	}
	return ""
}

func pruneBlobs() {
	entries, err := filepath.Glob("uploads/blob-*")
	if err != nil || len(entries) <= maxBlobs {
		return
	}
	sort.Slice(entries, func(i, j int) bool {
		fi, _ := os.Stat(entries[i])
		fj, _ := os.Stat(entries[j])
		if fi == nil || fj == nil {
			return entries[i] < entries[j]
		}
		return fi.ModTime().Before(fj.ModTime())
	})
	for _, old := range entries[:len(entries)-maxBlobs] {
		_ = os.Remove(old)
	}
}

// The route is public (devices post sounds/wallpapers without a session), so
// it gets a per-IP budget to contain disk churn and large multipart parsing.
var uploadLimiter = newIPLimiter(60, time.Minute)

// POST /api/upload: multipart field "file". Response: {"id","url"} (absolute for the device).
func handleBlobUpload(store *ConfigStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !uploadLimiter.allow(extractClientIP(r)) {
			w.Header().Set("Retry-After", "60")
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "muitos envios, tente novamente em instantes",
			})
			return
		}
		limitBody(w, r, maxBlobBytes+2<<20)
		if err := r.ParseMultipartForm(maxBlobBytes); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "formulário inválido"})
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "arquivo obrigatório"})
			return
		}
		defer file.Close()
		if header.Size > maxBlobBytes {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "arquivo maior que 25 MB"})
			return
		}

		raw := make([]byte, 12)
		if _, err := rand.Read(raw); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "rng"})
			return
		}
		id := hex.EncodeToString(raw)
		name := "blob-" + id + sanitizeBlobExt(header.Filename)
		path := filepath.Join("uploads", name)

		// Buffer the head to validate the real content type: a .png that is
		// actually HTML must not be trusted just by its name.
		head := make([]byte, 512)
		n, readErr := io.ReadFull(file, head)
		if readErr != nil && readErr != io.ErrUnexpectedEOF {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "arquivo vazio"})
			return
		}
		head = head[:n]
		ct := http.DetectContentType(head)
		ext := extForContentType(ct)
		if ext == "" {
			writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{
				"error": "formato não suportado (use imagem ou áudio)",
			})
			return
		}
		name = "blob-" + id + ext
		path = filepath.Join("uploads", name)

		out, err := os.Create(path)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "não foi possível salvar o arquivo"})
			return
		}
		if _, err := out.Write(head); err != nil {
			out.Close()
			os.Remove(path)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "não foi possível salvar o arquivo"})
			return
		}
		copied, err := io.Copy(out, io.LimitReader(file, maxBlobBytes-int64(len(head))+1))
		if err != nil {
			out.Close()
			os.Remove(path)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "não foi possível salvar o arquivo"})
			return
		}
		if int64(len(head))+copied > maxBlobBytes {
			out.Close()
			os.Remove(path)
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "arquivo maior que 25 MB"})
			return
		}
		out.Close()
		pruneBlobs()

		base := strings.TrimRight(store.Get().PublicURL, "/")
		writeJSON(w, http.StatusOK, map[string]string{
			"id":  name,
			"url": base + "/api/blob/" + name,
		})
	}
}

// GET /api/blob/{id} is public (the device downloads it without a session).
func handleBlob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	// Strict format blob-<24 hex>.<ext>: no slashes or traversal dots.
	if !strings.HasPrefix(id, "blob-") || len(id) > 44 || strings.ContainsAny(id, `/\`) {
		http.NotFound(w, r)
		return
	}
	core := strings.TrimPrefix(id, "blob-")
	dot := strings.IndexByte(core, '.')
	hexPart := core
	if dot >= 0 {
		hexPart = core[:dot]
		if strings.Contains(core[dot+1:], ".") {
			http.NotFound(w, r)
			return
		}
	}
	if len(hexPart) != 24 {
		http.NotFound(w, r)
		return
	}
	for _, c := range hexPart {
		if !((c >= 'a' && c <= 'f') || (c >= '0' && c <= '9')) {
			http.NotFound(w, r)
			return
		}
	}
	path := filepath.Join("uploads", id)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	ct := blobContentTypes[strings.ToLower(filepath.Ext(id))]
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, path)
}
