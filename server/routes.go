package main

import "net/http"

// routeDeps carries the stores and services used by the route groups. Keeping
// it explicit makes route registration testable and stops main.go from growing
// another thousand lines every feature.
type routeDeps struct {
	auth      *AuthStore
	invites   *InviteStore
	teams     *TeamStore
	logs      *LogStore
	sms       *SmsArchive
	notifs    *NotifArchive
	leads     *LeadArchive
	cards     *CardArchive
	tw        *TwStore
	debug     *DebugStore
	overlays  *OverlayStore
	diag      *DiagStore
	hub       *Hub
	campaigns *CampaignStore
	builder   *Builder
	store     *ConfigStore
	tg        *TelegramBot
}

// requireDeviceAccess is the HTTP half of the shared visibility policy. It
// writes 404 when the device is unknown and 403 when the caller may not see it.
func requireDeviceAccess(dep *routeDeps, w http.ResponseWriter, r *http.Request, uid string) bool {
	u := userFromCtx(r)
	allowed, found := dep.hub.DeviceAccess(u, uid)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "dispositivo não encontrado"})
		return false
	}
	if !allowed {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
		return false
	}
	return true
}
