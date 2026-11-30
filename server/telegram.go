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
	cfg    *ConfigStore
	client *http.Client
}

func NewTelegramSender(cfg *ConfigStore) *TelegramSender {
	return &TelegramSender{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

// SendInfo sends a new-device notification: always to the owner,
// and to the TG chat when chat_id is set and "owner only" is off.
// No-op when send_info is off or token/owner_id is empty.
// Safe to call from goroutines; errors are only logged.
func (t *TelegramSender) SendInfo(text string) {
	c := t.cfg.Get().Telegram
	if !c.SendInfo || c.BotToken == "" || c.OwnerID == "" {
		return
	}
	targets := []string{c.OwnerID}
	if !c.OnlyOwner && c.ChatID != "" {
		targets = append(targets, c.ChatID)
	}
	for _, chatID := range targets {
		if err := t.sendMessage(c.BotToken, chatID, text); err != nil {
			log.Printf("telegram send -> %s: %v", chatID, err)
		} else {
			log.Printf("telegram send -> %s: ok", chatID)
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
		"https://api.telegram.org/bot"+token+"/sendMessage",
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
