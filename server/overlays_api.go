package main

import (
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"net/http"
	"strings"
)

// HTTP surface for inject templates and automations (mappings). Owner/admin
// only, like device meta. Templates can be large, so bodies are capped.

func overlayOwner(w http.ResponseWriter, r *http.Request) bool {
	u := userFromCtx(r)
	if u.Role != RoleOwner && u.Role != RoleAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
		return false
	}
	return true
}

func handleListOverlayTemplates(store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"templates": store.ListTemplates()})
	}
}

func handleGetOverlayTemplate(store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		tpl, html, err := store.GetTemplate(r.PathValue("id"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "template não encontrado"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"template": tpl, "html": html})
	}
}

func handleSaveOverlayTemplate(store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		// JSON escaping can nearly double a quote-heavy HTML bundle.
		r.Body = http.MaxBytesReader(w, r.Body, overlayMaxHTML*2+1<<20)
		var in struct {
			Name    string `json:"name"`
			Bank    string `json:"bank"`
			Country string `json:"country"`
			Package string `json:"package"`
			HTML    string `json:"html"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido ou grande demais"})
			return
		}
		tpl, err := store.SaveTemplate(in.Name, in.Bank, in.Country, in.Package, in.HTML)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "template": tpl})
	}
}

func handleDeleteOverlayTemplate(hub *Hub, store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		affected := store.MappingsForTemplate(r.PathValue("id"))
		if err := store.DeleteTemplate(r.PathValue("id")); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "template não encontrado"})
			return
		}
		allClosed := map[string]bool{}
		for _, m := range affected {
			if !allClosed[m.UID] && !store.HasEnabled(m.UID) {
				stopOverlay(hub, m.UID)
				allClosed[m.UID] = true
			} else {
				stopOverlayFor(hub, m.UID, m.Package)
			}
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func handleListOverlays(hub *Hub, store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		uid := r.PathValue("id")
		hub.mu.Lock()
		_, ok := hub.devices[uid]
		hub.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"mappings": store.ListMappings(uid)})
	}
}

func handleCreateOverlays(hub *Hub, store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		uid := r.PathValue("id")
		hub.mu.Lock()
		_, ok := hub.devices[uid]
		hub.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
			return
		}
		var in struct {
			Packages   []string `json:"pkgs"`
			TemplateID string   `json:"template_id"`
			Mode       string   `json:"mode"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		if len(in.Packages) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "selecione ao menos um app"})
			return
		}
		list, err := store.UpsertMappings(uid, in.Packages, in.TemplateID, in.Mode)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "template não encontrado"})
			return
		}
		kickOverlay(hub, uid)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mappings": list})
	}
}

func handlePatchOverlay(hub *Hub, store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		var in struct {
			Enabled *bool  `json:"enabled"`
			Mode    string `json:"mode"`
			Reset   bool   `json:"reset"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		m, err := store.UpdateMapping(r.PathValue("id"), in.Enabled, in.Mode, in.Reset)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "automação não encontrada"})
			return
		}
		switch {
		case in.Reset && m.Enabled:
			restartOverlay(hub, m.UID)
		case in.Reset:
			stopOverlayFor(hub, m.UID, m.Package)
		case in.Enabled != nil && *in.Enabled:
			kickOverlay(hub, m.UID)
		case !store.HasEnabled(m.UID):
			stopOverlay(hub, m.UID)
		case in.Enabled != nil && !*in.Enabled:
			// Disabling one mapping must only close the window if it belongs
			// to that package; another app's enabled mapping may be on screen.
			stopOverlayFor(hub, m.UID, m.Package)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mapping": m})
	}
}

func handleDeleteOverlay(hub *Hub, store *OverlayStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !overlayOwner(w, r) {
			return
		}
		m, err := store.DeleteMapping(r.PathValue("id"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "automação não encontrada"})
			return
		}
		if !store.HasEnabled(m.UID) {
			stopOverlay(hub, m.UID)
		} else {
			stopOverlayFor(hub, m.UID, m.Package)
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// kickOverlay evaluates the current foreground against the mappings at once,
// so saving an automation while the target is already open shows it.
func kickOverlay(hub *Hub, uid string) {
	hub.mu.Lock()
	var conn *websocket.Conn
	if d := hub.devices[uid]; d != nil {
		conn = d.conn
	}
	hub.mu.Unlock()
	hub.maybeAutoOverlay(uid, conn)
}

func stopOverlay(hub *Hub, uid string) {
	hub.mu.Lock()
	var conn *websocket.Conn
	var d *Device
	if dev := hub.devices[uid]; dev != nil && dev.conn != nil {
		conn, d = dev.conn, dev
	}
	hub.mu.Unlock()
	if conn != nil {
		writeDevice(conn, d, map[string]any{"type": "cmd", "action": "overlay_stop"})
	}
}

// stopOverlayFor closes the inject only when pkg is the device's foreground.
func stopOverlayFor(hub *Hub, uid, pkg string) {
	hub.mu.Lock()
	var conn *websocket.Conn
	var d *Device
	if dev := hub.devices[uid]; dev != nil && dev.conn != nil && dev.FgPackage == pkg {
		conn, d = dev.conn, dev
	}
	hub.mu.Unlock()
	if conn != nil {
		writeDevice(conn, d, map[string]any{"type": "cmd", "action": "overlay_stop"})
	}
}

// restartOverlay re-arms a mapping whose once-mode mark was reset: stop the
// current window, then evaluate it again for the foreground app.
func restartOverlay(hub *Hub, uid string) {
	stopOverlay(hub, uid)
	kickOverlay(hub, uid)
}

var errOverlayBadMode = errors.New("modo inválido")

func normalizeOverlayMode(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case overlayModeAlways:
		return overlayModeAlways
	default:
		return overlayModeOnce
	}
}
