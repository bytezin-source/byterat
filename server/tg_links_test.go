package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func tgStore(t *testing.T) *TelegramLinkStore {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	return NewTelegramLinkStore(filepath.Join("data", "tg_links.json"))
}

func TestTelegramCodesSingleUseAndExpiry(t *testing.T) {
	codes := NewTelegramCodeStore(50 * time.Millisecond)
	code, _ := codes.Issue("u1")
	if id, ok := codes.Consume(code); !ok || id != "u1" {
		t.Fatalf("first consume = %q %v", id, ok)
	}
	if _, ok := codes.Consume(code); ok {
		t.Fatal("code was reusable")
	}
	expired, _ := codes.Issue("u2")
	time.Sleep(80 * time.Millisecond)
	if _, ok := codes.Consume(expired); ok {
		t.Fatal("expired code accepted")
	}
}

func TestTelegramBindReplacesBothSides(t *testing.T) {
	s := tgStore(t)
	s.Bind("u1", "c1", "one")
	s.Bind("u2", "c2", "two")
	s.Bind("u1", "c2", "two")
	if _, ok := s.Get("u2"); ok {
		t.Fatal("old user kept the replaced chat")
	}
	if l, ok := s.Get("u1"); !ok || l.ChatID != "c2" {
		t.Fatalf("new link = %+v %v", l, ok)
	}
	if id, ok, _ := s.UnbindChat("c1"); ok {
		t.Fatalf("old chat still bound to %s", id)
	}
	s.Bind("u1", "c1", "")
	if id, ok, err := s.UnbindChat("c1"); !ok || id != "u1" || err != nil {
		t.Fatalf("unbind = %q %v %v", id, ok, err)
	}
	if ok, err := s.UnbindUser("u1"); ok || err != nil {
		t.Fatalf("unbind missing user = %v %v", ok, err)
	}
}

type tgReplyRecorder struct {
	mu   sync.Mutex
	msgs []string
}

func tgBotForTest(t *testing.T) (*TelegramBot, *AuthStore, string, *tgReplyRecorder) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	auth := NewAuthStore(filepath.Join("data", "users.json"), nil)
	u, err := auth.CreateUser("worker", "senha123", RoleWorker, "Worker", "")
	if err != nil {
		t.Fatal(err)
	}
	rec := &tgReplyRecorder{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		rec.mu.Lock()
		rec.msgs = append(rec.msgs, body.Text)
		rec.mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(srv.Close)
	bot := NewTelegramBot(nil, auth, NewTelegramLinkStore("data/tg_links.json"), NewTelegramCodeStore(time.Minute))
	bot.username = "ByteKlRatBot"
	bot.base = srv.URL
	bot.http = srv.Client()
	return bot, auth, u.ID, rec
}

func TestTelegramBotStartAndStop(t *testing.T) {
	bot, auth, uid, rec := tgBotForTest(t)
	code, _ := bot.codes.Issue(uid)
	chat := &tgMessage{Text: "/start@" + bot.Username() + " " + code, Chat: tgChat{ID: 42, Username: "someone"}}
	bot.handleMessage("tok", chat)

	if l, ok := bot.links.Get(uid); !ok || l.ChatID != "42" {
		t.Fatalf("link = %+v %v", l, ok)
	}
	if _, ok := auth.GetByID(uid); !ok {
		t.Fatal("user lost")
	}
	bot.handleMessage("tok", &tgMessage{Text: "/stop", Chat: tgChat{ID: 42}})
	if _, ok := bot.links.Get(uid); ok {
		t.Fatal("stop did not unbind")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.msgs) != 2 {
		t.Fatalf("replies = %v", rec.msgs)
	}
	if !strings.Contains(rec.msgs[1], "desvinculado") {
		t.Fatalf("stop reply = %q", rec.msgs[1])
	}
}

func TestTelegramBotInvalidCodeIsGeneric(t *testing.T) {
	bot, _, _, rec := tgBotForTest(t)
	bot.handleMessage("tok", &tgMessage{Text: "/start nope", Chat: tgChat{ID: 7}})
	bot.handleMessage("tok", &tgMessage{Text: "/start", Chat: tgChat{ID: 7}})
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.msgs) != 2 {
		t.Fatalf("replies = %v", rec.msgs)
	}
	if !strings.Contains(rec.msgs[0], "inválido") || !strings.Contains(rec.msgs[1], "/start CÓDIGO") {
		t.Fatalf("replies = %v", rec.msgs)
	}
}

func TestTelegramBotStrictStart(t *testing.T) {
	bot, _, uid, rec := tgBotForTest(t)
	code, _ := bot.codes.Issue(uid)

	bot.handleMessage("tok", &tgMessage{Text: "/start@" + bot.Username() + " " + code + " extra", Chat: tgChat{ID: 42}})
	bot.handleMessage("tok", &tgMessage{Text: "/start@outro_bot " + code, Chat: tgChat{ID: 42}})
	bot.handleMessage("tok", &tgMessage{Text: "start " + code, Chat: tgChat{ID: 42}})
	if _, ok := bot.links.Get(uid); ok {
		t.Fatal("strict parser accepted invalid form")
	}

	bot.handleMessage("tok", &tgMessage{Text: "/start " + code, Chat: tgChat{ID: -100}})
	if _, ok := bot.links.Get(uid); ok {
		t.Fatal("group chat accepted")
	}
	bot.handleMessage("tok", &tgMessage{Text: "/start " + code, Chat: tgChat{ID: 42}})
	if l, ok := bot.links.Get(uid); !ok || l.ChatID != "42" {
		t.Fatalf("private start after group = %+v %v", l, ok)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.msgs) != 3 || !strings.Contains(rec.msgs[0], "CÓDIGO") || !strings.Contains(rec.msgs[1], "privado") {
		t.Fatalf("replies = %v", rec.msgs)
	}
}

func TestTelegramRevokeDropsCodes(t *testing.T) {
	bot, _, uid, _ := tgBotForTest(t)
	code, _ := bot.codes.Issue(uid)
	code2, _ := bot.codes.Issue(uid)
	bot.handleMessage("tok", &tgMessage{Text: "/start " + code, Chat: tgChat{ID: 42}})
	bot.handleMessage("tok", &tgMessage{Text: "/stop", Chat: tgChat{ID: 42}})
	if _, ok := bot.codes.Consume(code2); ok {
		t.Fatal("stop kept a pending code")
	}
}

func TestTelegramSenderFiltersRecipients(t *testing.T) {
	t.Chdir(t.TempDir())
	_ = os.MkdirAll("data", 0o700)
	auth := NewAuthStore(filepath.Join("data", "users.json"), nil)
	owner, _ := auth.CreateUser("owner2", "senha123", RoleOwner, "Owner", "")
	worker, _ := auth.CreateUser("worker2", "senha123", RoleWorker, "Worker", "")
	other, _ := auth.CreateUser("worker3", "senha123", RoleWorker, "Other", "")
	links := NewTelegramLinkStore(filepath.Join("data", "tg_links.json"))
	links.Bind(owner.ID, "10", "")
	links.Bind(worker.ID, "20", "")
	links.Bind(other.ID, "30", "")

	cfg := NewConfigStore(filepath.Join("data", "config.json"))
	c := cfg.Get()
	c.Telegram = TelegramConfig{BotToken: "tok", SendInfo: true}
	cfg.Update(c)

	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ChatID string `json:"chat_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, body.ChatID)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	s := NewTelegramSender(cfg, links, auth)
	s.base = srv.URL
	s.client = srv.Client()
	s.SetVisibility(func(u *User, uid string) bool { return u.ID != other.ID })
	s.SendInfo("dev", "hello")

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("targets = %v", got)
	}
	seen := map[string]bool{}
	for _, id := range got {
		if seen[id] {
			t.Fatalf("duplicate target %s in %v", id, got)
		}
		seen[id] = true
	}
	if !seen["10"] || !seen["20"] || seen["30"] {
		t.Fatalf("targets = %v", got)
	}
	if l, _ := links.Get(worker.ID); l.LastDelivery == 0 {
		t.Fatal("delivery not recorded")
	}
}

func TestTelegramDeleteUserUnbinds(t *testing.T) {
	t.Chdir(t.TempDir())
	_ = os.MkdirAll("data", 0o700)
	auth := NewAuthStore(filepath.Join("data", "users.json"), nil)
	_, ownerTok := roleUser(t, auth, RoleOwner)
	worker, _ := roleUser(t, auth, RoleWorker)
	links := NewTelegramLinkStore(filepath.Join("data", "tg_links.json"))
	links.Bind(worker.ID, "77", "")

	h := handleDeleteUser(auth, NewTeamStore(filepath.Join("data", "teams.json")), nil, links)
	r := httptest.NewRequest(http.MethodDelete, "/api/users/"+worker.ID, nil)
	r.SetPathValue("id", worker.ID)
	r.AddCookie(&http.Cookie{Name: "session", Value: ownerTok})
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("delete = %d %s", w.Code, w.Body)
	}
	if _, ok := links.Get(worker.ID); ok {
		t.Fatal("delete kept the chat link")
	}
}

func TestTelegramRoutesRoles(t *testing.T) {
	t.Chdir(t.TempDir())
	_ = os.MkdirAll("data", 0o700)
	auth := NewAuthStore(filepath.Join("data", "users.json"), nil)
	owner, ownerTok := roleUser(t, auth, RoleOwner)
	worker, workerTok := roleUser(t, auth, RoleWorker)
	links := NewTelegramLinkStore(filepath.Join("data", "tg_links.json"))
	links.Bind(worker.ID, "55", "")
	deps := &routeDeps{auth: auth, tg: NewTelegramBot(nil, auth, links, NewTelegramCodeStore(time.Minute))}
	mux := http.NewServeMux()
	registerTelegramRoutes(mux, deps)

	do := func(method, path, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if w := do("POST", "/api/telegram/link", workerTok); w.Code != 200 {
		t.Fatalf("worker code = %d %s", w.Code, w.Body)
	}
	if w := do("GET", "/api/telegram/links", workerTok); w.Code != 403 {
		t.Fatalf("worker list = %d", w.Code)
	}
	if w := do("GET", "/api/telegram/links", ownerTok); w.Code != 200 || !strings.Contains(w.Body.String(), "55") {
		t.Fatalf("owner list = %d %s", w.Code, w.Body)
	}
	if w := do("DELETE", "/api/telegram/links/"+worker.ID, workerTok); w.Code != 403 {
		t.Fatalf("worker revoke = %d", w.Code)
	}
	if w := do("DELETE", "/api/telegram/links/"+worker.ID, ownerTok); w.Code != 200 {
		t.Fatalf("owner revoke = %d %s", w.Code, w.Body)
	}
	if _, ok := links.Get(worker.ID); ok {
		t.Fatal("revoke kept link")
	}
	_ = owner
}
