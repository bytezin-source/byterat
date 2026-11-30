package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	panelDir     = "panel"
	maxPanelSize = 8 << 20 // 8 MB
)

type PanelFileInfo struct {
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	UpdatedAt time.Time `json:"updated_at"`
	Source    string    `json:"source"` // "disk" | "embed"
}

// handlePanelList GET /api/panel
// Returns the status of every allowed file: disk (overridden) or embed (built-in).
func handlePanelList(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}

		var result []PanelFileInfo
		for name := range panelAllowed {
			info := PanelFileInfo{Name: name, Source: "embed"}
			diskPath := filepath.Join(panelDir, name)
			if fi, err := os.Stat(diskPath); err == nil {
				info.Source = "disk"
				info.Size = fi.Size()
				info.UpdatedAt = fi.ModTime().UTC()
			}
			result = append(result, info)
		}
		sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
		writeJSON(w, http.StatusOK, result)
	})
}

// handlePanelUpload POST /api/panel
// multipart: file=<content>, name=<index.html|style.css|login.html|login.css>
// Saves the file under panel/: the server starts serving it immediately.
func handlePanelUpload(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}

		limitBody(w, r, maxPanelSize+2<<20)
		if err := r.ParseMultipartForm(maxPanelSize + 1<<20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "multipart: " + err.Error()})
			return
		}

		name := r.FormValue("name")
		if _, ok := panelAllowed[name]; !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "permitidos apenas: index.html, style.css, login.html, login.css, invite.html, landing.html",
			})
			return
		}

		fh, _, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file obrigatório"})
			return
		}
		defer fh.Close()

		data, err := io.ReadAll(io.LimitReader(fh, maxPanelSize+1))
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "leitura: " + err.Error()})
			return
		}
		if int64(len(data)) > maxPanelSize {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "arquivo > 8 MB"})
			return
		}

		diskPath := filepath.Join(panelDir, name)
		// Unique temp file per upload: a fixed ".tmp" name makes two concurrent
		// uploads rename/remove each other's file.
		tmpf, err := os.CreateTemp(panelDir, name+".*.tmp")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gravação: " + err.Error()})
			return
		}
		tmp := tmpf.Name()
		_, werr := tmpf.Write(data)
		if werr == nil {
			werr = tmpf.Sync()
		}
		cerr := tmpf.Close()
		if werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Chmod(tmp, 0644)
		}
		if werr == nil {
			werr = os.Rename(tmp, diskPath)
		}
		if werr != nil {
			_ = os.Remove(tmp)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "gravação: " + werr.Error()})
			return
		}

		fi, _ := os.Stat(diskPath)
		info := PanelFileInfo{Name: name, Source: "disk", Size: int64(len(data))}
		if fi != nil {
			info.UpdatedAt = fi.ModTime().UTC()
		}
		writeJSON(w, http.StatusOK, info)
	})
}

// handlePanelDelete DELETE /api/panel/{file}
// Removes the disk override: the server serves the embedded file again.
func handlePanelDelete(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}

		name := r.PathValue("file")
		if _, ok := panelAllowed[name]; !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "arquivo desconhecido"})
			return
		}

		diskPath := filepath.Join(panelDir, name)
		if err := os.Remove(diskPath); err != nil && !os.IsNotExist(err) {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "source": "embed"})
	})
}
