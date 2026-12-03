package main

import "net/http"

// Telegram chat binding. Every session can bind its own chat; only the owner
// lists or revokes other users' links.
func registerTelegramRoutes(mux *http.ServeMux, dep *routeDeps) {
	mux.HandleFunc("POST /api/telegram/link", dep.auth.RequireJSON(handleTgLinkCode(dep)))
	mux.HandleFunc("GET /api/telegram/link", dep.auth.RequireJSON(handleTgLinkStatus(dep)))
	mux.HandleFunc("DELETE /api/telegram/link", dep.auth.RequireJSON(handleTgLinkUnbind(dep)))
	mux.HandleFunc("GET /api/telegram/links", dep.auth.RequireJSON(handleTgLinkList(dep)))
	mux.HandleFunc("DELETE /api/telegram/links/{id}", dep.auth.RequireJSON(handleTgLinkRevoke(dep)))
}

func handleTgLinkCode(dep *routeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		code, expires := dep.tg.codes.Issue(u.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"code": code, "expires_at": expires, "bot_username": dep.tg.Username(),
		})
	}
}

func handleTgLinkStatus(dep *routeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		link, ok := dep.tg.links.Get(u.ID)
		if !ok {
			writeJSON(w, http.StatusOK, map[string]any{
				"bound": false, "bot_username": dep.tg.Username(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"bound": true, "chat_id": link.ChatID, "username": link.Username,
			"bound_at": link.BoundAt, "last_delivery": link.LastDelivery,
			"bot_username": dep.tg.Username(),
		})
	}
}

func handleTgLinkUnbind(dep *routeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		ok, err := dep.tg.links.UnbindUser(u.ID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "não consegui salvar a remoção: " + err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "chat não vinculado"})
			return
		}
		dep.tg.codes.RevokeUser(u.ID)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func handleTgLinkList(dep *routeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := userFromCtx(r); u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		type row struct {
			TelegramLink
			Login string `json:"login"`
			Nick  string `json:"nick"`
		}
		out := make([]row, 0)
		for _, l := range dep.tg.links.List() {
			u, ok := dep.auth.GetByID(l.UserID)
			if !ok {
				continue
			}
			out = append(out, row{TelegramLink: l, Login: u.Login, Nick: u.Nick})
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func handleTgLinkRevoke(dep *routeDeps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if u := userFromCtx(r); u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		id := r.PathValue("id")
		ok, err := dep.tg.links.UnbindUser(id)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "não consegui salvar a revogação: " + err.Error()})
			return
		}
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "vínculo não encontrado"})
			return
		}
		dep.tg.codes.RevokeUser(id)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
