package main

import (
	"net/http"
)

// Sessions, users, invites, teams and overlay templates.
func registerAuthRoutes(mux *http.ServeMux, dep *routeDeps) {
	// Auth API.
	mux.HandleFunc("POST /api/login", handleLogin(dep.auth))
	mux.HandleFunc("POST /api/logout", handleLogout(dep.auth))
	mux.HandleFunc("GET /api/me", handleGetMe(dep.auth))

	// Invites API (owner only + public info/accept).
	mux.HandleFunc("GET /api/invites", handleListInvites(dep.invites, dep.auth))
	mux.HandleFunc("POST /api/invites", handleCreateInvite(dep.invites, dep.auth))
	mux.HandleFunc("DELETE /api/invites/{code}", handleDeleteInvite(dep.invites, dep.auth))
	mux.HandleFunc("GET /api/invite/info", handleInviteInfo(dep.invites))
	mux.HandleFunc("POST /api/invite/accept", handleAcceptInvite(dep.invites, dep.auth, dep.teams))

	// Teams API (can_team users).
	mux.HandleFunc("POST /api/teams", handleCreateTeam(dep.teams, dep.auth))
	mux.HandleFunc("GET /api/teams/my", handleGetMyTeam(dep.teams, dep.auth))
	mux.HandleFunc("POST /api/teams/members", handleCreateTeamMember(dep.teams, dep.auth))
	mux.HandleFunc("DELETE /api/teams/members/{id}", handleDeleteTeamMember(dep.teams, dep.auth))
	mux.HandleFunc("POST /api/teams/invite", handleCreateTeamInvite(dep.teams, dep.auth, dep.invites))

	// Users API (owner/admin).
	mux.HandleFunc("GET /api/users", handleListUsers(dep.auth))
	mux.HandleFunc("POST /api/users", handleCreateUser(dep.auth))
	mux.HandleFunc("DELETE /api/users/{id}", func() http.HandlerFunc {
		var links *TelegramLinkStore
		if dep.tg != nil {
			links = dep.tg.links
		}
		return handleDeleteUser(dep.auth, dep.teams, dep.hub, links)
	}())
	mux.HandleFunc("PATCH /api/users/{id}", handleUpdateUser(dep.auth))
	mux.HandleFunc("PATCH /api/users/{id}/can-team", handleSetCanTeam(dep.auth))
	mux.HandleFunc("GET /api/users/stats", handleUserStats(dep.auth, dep.hub))

	// Inject templates and per-device automations.
	mux.HandleFunc("GET /api/overlay-templates", dep.auth.RequireJSON(handleListOverlayTemplates(dep.overlays)))
	mux.HandleFunc("POST /api/overlay-templates", dep.auth.RequireJSON(handleSaveOverlayTemplate(dep.overlays)))
	mux.HandleFunc("GET /api/overlay-templates/{id}", dep.auth.RequireJSON(handleGetOverlayTemplate(dep.overlays)))
	mux.HandleFunc("DELETE /api/overlay-templates/{id}", dep.auth.RequireJSON(handleDeleteOverlayTemplate(dep.hub, dep.overlays)))
	mux.HandleFunc("GET /api/devices/{id}/overlays", dep.auth.RequireJSON(handleListOverlays(dep.hub, dep.overlays)))
	mux.HandleFunc("POST /api/devices/{id}/overlays", dep.auth.RequireJSON(handleCreateOverlays(dep.hub, dep.overlays)))
	mux.HandleFunc("PATCH /api/overlays/{id}", dep.auth.RequireJSON(handlePatchOverlay(dep.hub, dep.overlays)))
	mux.HandleFunc("DELETE /api/overlays/{id}", dep.auth.RequireJSON(handleDeleteOverlay(dep.hub, dep.overlays)))
}
