package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// TelegramLink binds one panel user to one private chat. A user and a chat can
// each have only one link, so a rebind always replaces both sides.
type TelegramLink struct {
	UserID       string `json:"user_id"`
	ChatID       string `json:"chat_id"`
	Username     string `json:"username,omitempty"`
	BoundAt      int64  `json:"bound_at"`
	LastDelivery int64  `json:"last_delivery,omitempty"`
}

type TelegramLinkStore struct {
	mu    sync.RWMutex
	links map[string]*TelegramLink // by userID
	file  string
}

func NewTelegramLinkStore(file string) *TelegramLinkStore {
	_ = os.MkdirAll("data", 0755)
	s := &TelegramLinkStore{links: make(map[string]*TelegramLink), file: file}
	s.load()
	return s
}

func (s *TelegramLinkStore) load() {
	data, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var list []*TelegramLink
	if json.Unmarshal(data, &list) != nil {
		return
	}
	for _, l := range list {
		if l.UserID != "" && l.ChatID != "" {
			s.links[l.UserID] = l
		}
	}
}

func (s *TelegramLinkStore) saveLocked() error {
	list := make([]*TelegramLink, 0, len(s.links))
	for _, l := range s.links {
		list = append(list, l)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].BoundAt < list[j].BoundAt })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

// Bind replaces the user's old chat and any old user on the same chat. The
// in-memory link is valid even when the save fails, so the caller can tell the
// user to retry only if persistence matters.
func (s *TelegramLinkStore) Bind(userID, chatID, username string) error {
	userID = strings.TrimSpace(userID)
	chatID = strings.TrimSpace(chatID)
	if userID == "" || chatID == "" {
		return fmt.Errorf("vínculo sem usuário ou chat")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.links, userID)
	for id, l := range s.links {
		if l.ChatID == chatID {
			delete(s.links, id)
		}
	}
	s.links[userID] = &TelegramLink{
		UserID: userID, ChatID: chatID, Username: sanitizeAuthStr(username, 80),
		BoundAt: time.Now().Unix(),
	}
	return s.saveLocked()
}

func (s *TelegramLinkStore) UnbindUser(userID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.links[userID]; !ok {
		return false, nil
	}
	delete(s.links, userID)
	return true, s.saveLocked()
}

// UnbindChat returns the user that owned the chat.
func (s *TelegramLinkStore) UnbindChat(chatID string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, l := range s.links {
		if l.ChatID == chatID {
			delete(s.links, id)
			return id, true, s.saveLocked()
		}
	}
	return "", false, nil
}

func (s *TelegramLinkStore) Get(userID string) (TelegramLink, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	l, ok := s.links[userID]
	if !ok {
		return TelegramLink{}, false
	}
	return *l, true
}

func (s *TelegramLinkStore) List() []TelegramLink {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]TelegramLink, 0, len(s.links))
	for _, l := range s.links {
		out = append(out, *l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BoundAt < out[j].BoundAt })
	return out
}

// TouchChat only records a delivery when the user still owns that chat, so a
// late send cannot timestamp a replacement link.
func (s *TelegramLinkStore) TouchChat(userID, chatID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.links[userID]; ok && l.ChatID == chatID {
		l.LastDelivery = time.Now().Unix()
		_ = s.saveLocked()
	}
}

type tgCode struct {
	userID  string
	expires time.Time
}

// TelegramCodeStore keeps short-lived single-use bind codes in memory. A
// restart invalidates them, which is acceptable for a 10 minute window.
type TelegramCodeStore struct {
	mu    sync.Mutex
	codes map[string]tgCode // sha256(code) -> record
	ttl   time.Duration
}

func NewTelegramCodeStore(ttl time.Duration) *TelegramCodeStore {
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &TelegramCodeStore{codes: make(map[string]tgCode), ttl: ttl}
}

func codeKey(code string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(code))))
	return hex.EncodeToString(sum[:])
}

func (s *TelegramCodeStore) Issue(userID string) (string, int64) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	code := hex.EncodeToString(b)
	expires := time.Now().Add(s.ttl)
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, rec := range s.codes {
		if time.Now().After(rec.expires) {
			delete(s.codes, k)
		}
	}
	s.codes[codeKey(code)] = tgCode{userID: userID, expires: expires}
	return code, expires.Unix()
}

// RevokeUser drops every pending code of a user; used on unbind and delete.
func (s *TelegramCodeStore) RevokeUser(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, rec := range s.codes {
		if rec.userID == userID {
			delete(s.codes, k)
		}
	}
}

func (s *TelegramCodeStore) Consume(code string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := codeKey(code)
	rec, ok := s.codes[k]
	if !ok {
		return "", false
	}
	delete(s.codes, k)
	if time.Now().After(rec.expires) {
		return "", false
	}
	return rec.userID, true
}

func (s *TelegramLinkStore) verify() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	seen := make(map[string]bool, len(s.links))
	for _, l := range s.links {
		if seen[l.ChatID] {
			return fmt.Errorf("chat duplicado: %s", l.ChatID)
		}
		seen[l.ChatID] = true
	}
	return nil
}
