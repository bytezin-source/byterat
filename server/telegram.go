package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"
)

// TelegramSender sends notifications through the Bot API. Settings are read from
// ConfigStore on every send, so token/id changes apply without a restart.
type TelegramSender struct {
	cfg     *ConfigStore
	links   *TelegramLinkStore
	auth    *AuthStore
	visible func(*User, string) bool
	client  *http.Client
	base    string
}

func NewTelegramSender(cfg *ConfigStore, links *TelegramLinkStore, auth *AuthStore) *TelegramSender {
	return &TelegramSender{
		cfg:    cfg,
		links:  links,
		auth:   auth,
		client: &http.Client{Timeout: 10 * time.Second},
		base:   telegramAPI,
	}
}

// SetVisibility wires the panel device policy without giving the sender a hub
// pointer at construction time.
func (t *TelegramSender) SetVisibility(fn func(*User, string) bool) {
	t.visible = fn
}

// SendInfo notifies the bound chats that may see uid. The owner receives every
// device; other users only receive devices allowed by the visibility policy.
// No-op when send_info is off or the token is empty.
// Safe to call from goroutines; errors are only logged.
func (t *TelegramSender) SendInfo(uid, text string) {
	c := t.cfg.Get().Telegram
	if !c.SendInfo || c.BotToken == "" {
		return
	}
	seen := make(map[string]bool)
	type target struct{ chatID, userID string }
	var targets []target
	add := func(chatID, userID string) {
		chatID = strings.TrimSpace(chatID)
		if chatID == "" || seen[chatID] {
			return
		}
		seen[chatID] = true
		targets = append(targets, target{chatID: chatID, userID: userID})
	}
	for _, l := range t.links.List() {
		u, ok := t.auth.GetByID(l.UserID)
		if !ok {
			continue
		}
		if u.Role == RoleOwner || (t.visible != nil && t.visible(u, uid)) {
			add(l.ChatID, l.UserID)
		}
	}
	for _, tg := range targets {
		// Revalidate at dispatch: a revoke, account delete or access change may
		// have happened since the list snapshot.
		if tg.userID != "" {
			l, ok := t.links.Get(tg.userID)
			if !ok || l.ChatID != tg.chatID {
				continue
			}
			u, ok := t.auth.GetByID(tg.userID)
			if !ok {
				continue
			}
			if u.Role != RoleOwner && (t.visible == nil || !t.visible(u, uid)) {
				continue
			}
		}
		if err := t.sendMessage(c.BotToken, tg.chatID, text); err != nil {
			log.Printf("telegram send -> %s: %s", tg.chatID, tgErr(err, c.BotToken))
			continue
		}
		log.Printf("telegram send -> %s: ok", tg.chatID)
		if tg.userID != "" {
			t.links.TouchChat(tg.userID, tg.chatID)
		}
	}
}

func (t *TelegramSender) sendMessage(token, chatID, text string) error {
	// Bot API rejects messages over 4096 characters.
	if len(text) > 4000 {
		text = text[:4000]
	}
	body, _ := json.Marshal(map[string]string{
		"chat_id":    strings.TrimSpace(chatID),
		"text":       text,
		"parse_mode": "HTML",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		t.base+"/bot"+token+"/sendMessage",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("resposta inválida da Bot API (HTTP %s)", resp.Status)
	}
	if !result.OK {
		return fmt.Errorf("Bot API: %s", result.Description)
	}
	return nil
}
