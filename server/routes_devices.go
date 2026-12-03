package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// Devices, FCM, diagnostics, panel files, DEX and logs.
func registerDeviceRoutes(mux *http.ServeMux, dep *routeDeps) {
	// Devices API.
	mux.HandleFunc("DELETE /api/devices/{id}", dep.auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		uid := r.PathValue("id")
		if !dep.hub.RemoveDevice(uid) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	// Device meta (custom name + hidden_from + worker assignment).
	mux.HandleFunc("GET /api/devices/{id}/meta", dep.auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		uid := r.PathValue("id")
		dep.hub.mu.Lock()
		d, ok := dep.hub.devices[uid]
		var customName string
		var hiddenFrom []string
		var workerNick string
		if ok {
			customName = d.CustomName
			hiddenFrom = d.HiddenFrom
			workerNick = d.WorkerNick
		}
		dep.hub.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
			return
		}
		if hiddenFrom == nil {
			hiddenFrom = []string{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"custom_name": customName,
			"hidden_from": hiddenFrom,
			"worker_nick": workerNick,
		})
	}))
	mux.HandleFunc("PATCH /api/devices/{id}/meta", dep.auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		uid := r.PathValue("id")
		var req struct {
			CustomName string   `json:"custom_name"`
			HiddenFrom []string `json:"hidden_from"`
			WorkerNick *string  `json:"worker_nick"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		dep.hub.mu.Lock()
		d, ok := dep.hub.devices[uid]
		if ok {
			d.CustomName = req.CustomName
			if req.HiddenFrom == nil {
				d.HiddenFrom = []string{}
			} else {
				d.HiddenFrom = req.HiddenFrom
			}
			if req.WorkerNick != nil {
				d.WorkerNick = sanitizeAuthStr(strings.TrimSpace(*req.WorkerNick), 80)
			}
			dep.hub.saveDevicesLocked()
			dep.hub.broadcastLocked()
		}
		dep.hub.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}))

	// FCM test (owner only): POST /api/fcm/test {"uid":"..."} → sends wake, returns result.
	mux.HandleFunc("POST /api/fcm/test", dep.auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		var req struct {
			UID string `json:"uid"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256)).Decode(&req); err != nil || req.UID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "uid obrigatório"})
			return
		}
		uid := sanitizeUid(req.UID)
		dep.hub.mu.Lock()
		d, ok := dep.hub.devices[uid]
		var token string
		if ok {
			token = d.FcmToken
		}
		dep.hub.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
			return
		}
		if token == "" {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "token FCM ausente (o dispositivo ainda não enviou o token)"})
			return
		}
		if dep.hub.fcm == nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "FCM desativado no servidor (service_account.json ausente)"})
			return
		}
		err := dep.hub.fcm.SendWake(token)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}))

	// Debug API (owner only).
	mux.HandleFunc("GET /api/debug", handleDebugSummary(dep.auth, dep.debug, dep.hub))
	mux.HandleFunc("GET /api/debug/{uid}", handleDebugDevice(dep.auth, dep.debug, dep.hub))

	// Panel hot-reload API.
	mux.HandleFunc("GET /api/panel", handlePanelList(dep.auth))
	mux.HandleFunc("POST /api/panel", handlePanelUpload(dep.auth))
	mux.HandleFunc("DELETE /api/panel/{file}", handlePanelDelete(dep.auth))

	// DEX module API.
	mux.HandleFunc("GET /api/dex", handleDexInfo(dep.auth))
	mux.HandleFunc("POST /api/dex", handleDexUpload(dep.auth))
	// /api/dex/deploy is for Gradle/CI: no session, only X-Module-Key.
	mux.HandleFunc("POST /api/dex/deploy", handleDexDeploy(dep.store, dep.hub))
	mux.HandleFunc("GET /api/dex/source", handleDexSource(dep.auth))
	mux.HandleFunc("POST /api/dex/build", handleDexBuild(dep.auth, dep.hub))
	mux.HandleFunc("POST /api/dex/push", dep.auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		online, queued, pushErr := dep.hub.BroadcastDex()
		if pushErr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": pushErr.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"online": online, "queued": queued})
	}))

	// Profile + Logs.
	mux.HandleFunc("GET /api/profile", handleProfile(dep.auth, dep.hub))
	mux.HandleFunc("PATCH /api/profile", handleUpdateProfile(dep.auth, dep.hub))
	mux.HandleFunc("POST /api/profile/avatar", handleAvatarUpload(dep.auth))
	mux.HandleFunc("POST /api/profile/avatar/preset", handlePresetAvatar(dep.auth))
	mux.HandleFunc("GET /api/avatars/{id}", handleAvatar(dep.auth))
	mux.HandleFunc("GET /api/show", handleShowStats(dep.auth, dep.hub))
	mux.HandleFunc("GET /api/logs", handleGetLogs(dep.auth, dep.logs, dep.teams))

}
