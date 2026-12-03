package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const telegramAPI = "https://api.telegram.org"

type tgUpdate struct {
	UpdateID int64      `json:"update_id"`
	Message  *tgMessage `json:"message"`
}

type tgMessage struct {
	Text string  `json:"text"`
	Chat tgChat  `json:"chat"`
	From *tgUser `json:"from"`
}

type tgChat struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type tgUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// TelegramBot long-polls the Bot API and binds chats to panel users through
// single-use codes. The token is read on every cycle so a panel change applies
// without a restart.
type TelegramBot struct {
	cfg   *ConfigStore
	auth  *AuthStore
	links *TelegramLinkStore
	codes *TelegramCodeStore
	base  string
	http  *http.Client

	mu       sync.RWMutex
	username string
	offset   int64
}

func NewTelegramBot(cfg *ConfigStore, auth *AuthStore, links *TelegramLinkStore, codes *TelegramCodeStore) *TelegramBot {
	return &TelegramBot{
		cfg: cfg, auth: auth, links: links, codes: codes, base: telegramAPI,
		http: &http.Client{Timeout: 35 * time.Second},
	}
}

func (b *TelegramBot) Username() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.username
}

func (b *TelegramBot) Run() {
	lastToken := ""
	for {
		token := strings.TrimSpace(b.cfg.Get().Telegram.BotToken)
		if token == "" {
			if lastToken != "" {
				lastToken = ""
				b.mu.Lock()
				b.username = ""
				b.offset = 0
				b.mu.Unlock()
			}
			time.Sleep(2 * time.Second)
			continue
		}
		if token != lastToken {
			lastToken = token
			b.mu.Lock()
			b.offset = 0
			b.username = ""
			b.mu.Unlock()
			b.refreshUsername(token)
		}
		updates, err := b.getUpdates(token)
		if err != nil {
			log.Printf("telegram poll: %v", err)
			time.Sleep(2 * time.Second)
			continue
		}
		for _, u := range updates {
			b.mu.Lock()
			if u.UpdateID >= b.offset {
				b.offset = u.UpdateID + 1
			}
			b.mu.Unlock()
			if u.Message != nil {
				b.handleMessage(token, u.Message)
			}
		}
	}
}

func (b *TelegramBot) refreshUsername(token string) {
	var out struct {
		OK     bool `json:"ok"`
		Result struct {
			Username string `json:"username"`
		} `json:"result"`
	}
	if err := b.call(token, "getMe", map[string]any{}, &out); err != nil || !out.OK {
		return
	}
	b.mu.Lock()
	b.username = out.Result.Username
	b.mu.Unlock()
}

func (b *TelegramBot) getUpdates(token string) ([]tgUpdate, error) {
	b.mu.RLock()
	offset := b.offset
	b.mu.RUnlock()
	var out struct {
		OK     bool       `json:"ok"`
		Result []tgUpdate `json:"result"`
	}
	payload := map[string]any{
		"offset": offset, "timeout": 25,
		"allowed_updates": []string{"message"},
	}
	if err := b.call(token, "getUpdates", payload, &out); err != nil {
		return nil, err
	}
	if !out.OK {
		return nil, fmt.Errorf("getUpdates recusado")
	}
	return out.Result, nil
}

func (b *TelegramBot) call(token, method string, payload any, out any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		b.base+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.http.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %s", method, tgErr(err, token))
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s HTTP %s", method, resp.Status)
	}
	return json.Unmarshal(data, out)
}

func (b *TelegramBot) reply(token, chatID, text string) {
	payload := map[string]any{"chat_id": chatID, "text": text}
	var out struct {
		OK bool `json:"ok"`
	}
	if err := b.call(token, "sendMessage", payload, &out); err != nil || !out.OK {
		log.Printf("telegram reply -> %s: %v", chatID, err)
	}
}

// tgErr strips the token from transport errors; net/http embeds the full URL.
func tgErr(err error, token string) string {
	return strings.ReplaceAll(err.Error(), token, "<token>")
}

// handleMessage is separated for tests; it performs no network call except the
// reply.
func (b *TelegramBot) handleMessage(token string, m *tgMessage) {
	chatID := strconv.FormatInt(m.Chat.ID, 10)
	fields := strings.Fields(strings.TrimSpace(m.Text))
	if len(fields) == 0 {
		return
	}
	word := strings.ToLower(fields[0])
	if !strings.HasPrefix(word, "/") {
		return
	}
	cmd, mention, hasMention := strings.Cut(word, "@")
	if hasMention {
		if name := strings.ToLower(b.Username()); name != "" && mention != name {
			return
		}
	}
	switch cmd {
	case "/start":
		if m.Chat.ID < 0 {
			b.reply(token, chatID, "Use o chat privado do bot: toque no nome dele e em Iniciar.")
			return
		}
		if len(fields) != 2 {
			b.reply(token, chatID, "Envie /start CÓDIGO com o código gerado no painel.")
			return
		}
		userID, ok := b.codes.Consume(fields[1])
		if !ok {
			b.reply(token, chatID, "Código inválido ou expirado. Gere outro no painel.")
			return
		}
		u, ok := b.auth.GetByID(userID)
		if !ok {
			b.reply(token, chatID, "Código inválido ou expirado. Gere outro no painel.")
			return
		}
		err := b.links.Bind(u.ID, chatID, m.Chat.Username)
		// The account can be deleted between GetByID and Bind; a re-check plus
		// UnbindUser keeps the delete handler's cleanup authoritative.
		if _, alive := b.auth.GetByID(u.ID); !alive {
			_, _ = b.links.UnbindUser(u.ID)
			b.reply(token, chatID, "Código inválido ou expirado. Gere outro no painel.")
			return
		}
		if err != nil {
			b.reply(token, chatID, "Chat vinculado a "+u.Login+", mas não consegui salvar. Se reiniciar, gere outro código.")
			return
		}
		b.reply(token, chatID, "Chat vinculado a "+u.Login+". Você receberá apenas os dispositivos que pode acessar.")
	case "/stop":
		id, ok, err := b.links.UnbindChat(chatID)
		if ok {
			b.codes.RevokeUser(id)
		}
		if err != nil {
			b.reply(token, chatID, "Chat desvinculado, mas não consegui salvar. Se reiniciar, use /stop de novo.")
			return
		}
		if !ok {
			b.reply(token, chatID, "Este chat não está vinculado.")
			return
		}
		if u, found := b.auth.GetByID(id); found {
			b.reply(token, chatID, "Chat desvinculado de "+u.Login+".")
			return
		}
		b.reply(token, chatID, "Chat desvinculado.")
	}
}

// escapeURL is kept for callers that build a bot URL manually.
func botURL(token, method string) string {
	return telegramAPI + "/bot" + url.PathEscape(token) + "/" + method
}
