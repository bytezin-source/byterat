package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type userPublic struct {
	ID        string `json:"id"`
	Login     string `json:"login"`
	Role      string `json:"role"`
	Nick      string `json:"nick"`
	CreatedAt int64  `json:"created_at"`
	CreatedBy string `json:"created_by,omitempty"`
	CanTeam   bool   `json:"can_team,omitempty"`
	TeamID    string `json:"team_id,omitempty"`
	Avatar    string `json:"avatar,omitempty"`
}

func toPublic(u *User) userPublic {
	return userPublic{
		ID:        u.ID,
		Login:     u.Login,
		Role:      u.Role,
		Nick:      u.Nick,
		CreatedAt: u.CreatedAt,
		CreatedBy: u.CreatedBy,
		CanTeam:   u.CanTeam,
		TeamID:    u.TeamID,
		Avatar:    u.Avatar,
	}
}

func handleGetMe(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":       u.ID,
			"login":    u.Login,
			"role":     u.Role,
			"nick":     u.Nick,
			"can_team": u.CanTeam,
			"team_id":  u.TeamID,
			"avatar":   avatarURLFor(u.ID),
		})
	})
}

// cookieSecure marks the session cookie Secure behind TLS or a TLS-terminating
// proxy. The tunnel forwards X-Forwarded-Proto.
func cookieSecure(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func handleLogin(auth *AuthStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.enforceOrigin(w, r) {
			return
		}
		var req struct {
			Login    string `json:"login"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requisição inválida"})
			return
		}
		req.Login = strings.TrimSpace(req.Login)
		key := extractClientIP(r) + "|" + strings.ToLower(req.Login)
		if blocked, left := auth.Throttled(key); blocked {
			w.Header().Set("Retry-After", strconv.Itoa(int(left.Seconds())+1))
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "muitas tentativas, aguarde alguns minutos",
			})
			return
		}
		_, token, ok := auth.Authenticate(req.Login, req.Password)
		if !ok {
			auth.RecordFailure(key)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "login ou senha inválidos"})
			return
		}
		auth.ClearFailures(key)
		http.SetCookie(w, &http.Cookie{
			Name:     "session",
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			Secure:   cookieSecure(r),
			SameSite: http.SameSiteLaxMode,
			MaxAge:   30 * 24 * 3600,
		})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func handleLogout(auth *AuthStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.enforceOrigin(w, r) {
			return
		}
		if c, err := r.Cookie("session"); err == nil {
			auth.Logout(c.Value)
		}
		http.SetCookie(w, &http.Cookie{
			Name:   "session",
			Value:  "",
			Path:   "/",
			Secure: cookieSecure(r),
			MaxAge: -1,
		})
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func handleListUsers(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		users := auth.ListUsers()
		out := make([]userPublic, len(users))
		for i, usr := range users {
			out[i] = toPublic(usr)
		}
		writeJSON(w, http.StatusOK, out)
	})
}

func handleCreateUser(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário pode criar usuários"})
			return
		}
		var req struct {
			Login    string `json:"login"`
			Password string `json:"password"`
			Role     string `json:"role"`
			Nick     string `json:"nick"`
			CanTeam  bool   `json:"can_team"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		created, err := auth.CreateUser(
			strings.TrimSpace(req.Login),
			req.Password,
			req.Role,
			strings.TrimSpace(req.Nick),
			u.ID,
		)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if req.CanTeam {
			auth.SetCanTeam(created.ID, true)
			// Re-read to get updated user
			if updated, ok := auth.GetByID(created.ID); ok {
				writeJSON(w, http.StatusOK, toPublic(updated))
				return
			}
		}
		writeJSON(w, http.StatusOK, toPublic(created))
	})
}

func handleDeleteUser(auth *AuthStore, teams *TeamStore, hub *Hub, links *TelegramLinkStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		id := r.PathValue("id")
		if id == u.ID {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "não é possível excluir você mesmo"})
			return
		}
		if err := auth.DeleteUser(id); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if teams != nil {
			teams.RemoveUser(id)
		}
		if hub != nil {
			hub.DisconnectUser(id)
		}
		if links != nil {
			_, _ = links.UnbindUser(id)
		}
		removeAvatar(id)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// handleUserStats returns per-worker device statistics.
func handleUserStats(auth *AuthStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		hub.mu.Lock()
		nickTotal := make(map[string]int)
		nickOnline := make(map[string]int)
		nickWeek := make(map[string]int)
		total, online := 0, 0
		weekAgo := time.Now().AddDate(0, 0, -7)
		weekNew := 0
		for _, d := range hub.devices {
			total++
			if d.Online {
				online++
			}
			if d.FirstSeen.After(weekAgo) {
				weekNew++
			}
			n := d.WorkerNick
			if n == "" {
				n = "__unassigned__"
			}
			nickTotal[n]++
			if d.Online {
				nickOnline[n]++
			}
			if d.FirstSeen.After(weekAgo) {
				nickWeek[n]++
			}
		}
		hub.mu.Unlock()

		users := auth.ListUsers()
		type workerStat struct {
			ID      string `json:"id"`
			Nick    string `json:"nick"`
			Login   string `json:"login"`
			Role    string `json:"role"`
			Total   int    `json:"total"`
			Online  int    `json:"online"`
			WeekNew int    `json:"week_new"`
		}
		var workers []workerStat
		for _, usr := range users {
			if usr.Role == RoleWorker {
				workers = append(workers, workerStat{
					ID:      usr.ID,
					Nick:    usr.Nick,
					Login:   usr.Login,
					Role:    usr.Role,
					Total:   nickTotal[usr.Nick],
					Online:  nickOnline[usr.Nick],
					WeekNew: nickWeek[usr.Nick],
				})
			}
		}
		if workers == nil {
			workers = []workerStat{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"total_devices":  total,
			"online_devices": online,
			"week_new":       weekNew,
			"unassigned":     nickTotal["__unassigned__"],
			"workers":        workers,
		})
	})
}

// editableRoles are the roles the owner/admin may assign; owner stays unique.
var editableRoles = map[string]bool{
	RoleWorker: true, RoleVbiver: true, RoleTrafer: true, RoleAdmin: true,
}

// handleUpdateUser changes role and team permission. Admins may edit common
// users, but only the owner edits another admin.
func handleUpdateUser(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		id := r.PathValue("id")
		if id == u.ID {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "não é possível alterar você mesmo"})
			return
		}
		target, ok := auth.GetByID(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "usuário não encontrado"})
			return
		}
		if target.Role == RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "o proprietário não muda"})
			return
		}
		if target.Role == RoleAdmin && u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário altera um administrador"})
			return
		}
		var req struct {
			Role    *string `json:"role"`
			CanTeam *bool   `json:"can_team"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 512)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		if req.Role != nil {
			role := *req.Role
			if !editableRoles[role] {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "função inválida"})
				return
			}
			if role != target.Role {
				auth.SetRole(id, role)
			}
		}
		if req.CanTeam != nil {
			auth.SetCanTeam(id, *req.CanTeam)
		}
		if updated, ok := auth.GetByID(id); ok {
			writeJSON(w, http.StatusOK, toPublic(updated))
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// handleSetCanTeam — PATCH /api/users/{id}/can-team (staff). Kept for callers
// that only toggle the team grant; the matrix matches handleUpdateUser.
func handleSetCanTeam(auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		id := r.PathValue("id")
		if id == u.ID {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "não é possível alterar você mesmo"})
			return
		}
		var req struct {
			CanTeam bool `json:"can_team"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 512)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		target, ok := auth.GetByID(id)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "usuário não encontrado"})
			return
		}
		if target.Role == RoleAdmin && u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário altera um administrador"})
			return
		}
		auth.SetCanTeam(target.ID, req.CanTeam)
		if updated, ok := auth.GetByID(id); ok {
			writeJSON(w, http.StatusOK, toPublic(updated))
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// handleProfile returns the current user profile.
func handleProfile(auth *AuthStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		hub.mu.Lock()
		total, online, weekNew := 0, 0, 0
		weekAgo := time.Now().AddDate(0, 0, -7)
		for _, d := range hub.devices {
			if u.Role == RoleWorker && !workerOwnsDevice(u, d) {
				continue
			}
			total++
			if d.Online {
				online++
			}
			if d.FirstSeen.After(weekAgo) {
				weekNew++
			}
		}
		hub.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"id":             u.ID,
			"login":          u.Login,
			"role":           u.Role,
			"nick":           u.Nick,
			"created_at":     u.CreatedAt,
			"devices_total":  total,
			"devices_online": online,
			"devices_week":   weekNew,
			"avatar":         avatarURLFor(u.ID),
			"phrase":         u.Phrase,
			"amount_cents":   u.Amount,
			"currency":       u.Currency,
		})
	})
}
