package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func testAuthStore(t *testing.T) *AuthStore {
	t.Helper()
	t.Chdir(t.TempDir())
	return NewAuthStore(filepath.Join("data", "users.json"), nil)
}

func TestCreateUserRejectsLoginOver50(t *testing.T) {
	as := testAuthStore(t)
	if _, err := as.CreateUser(strings.Repeat("a", 60), "senha123", RoleWorker, "", ""); err == nil {
		t.Fatal("60-char login accepted")
	}
	login := strings.Repeat("b", 50)
	u, err := as.CreateUser(login, "senha123", RoleWorker, "", "")
	if err != nil {
		t.Fatalf("50-char login rejected: %v", err)
	}
	if _, _, ok := as.Authenticate(u.Login, "senha123"); !ok {
		t.Fatal("created user cannot authenticate")
	}
}

func TestCreateUserRejectsPasswordOver72Bytes(t *testing.T) {
	as := testAuthStore(t)
	if _, err := as.CreateUser("curto", strings.Repeat("x", 73), RoleWorker, "", ""); err == nil {
		t.Fatal("73-byte password accepted")
	}
	if _, err := as.CreateUser("borda", strings.Repeat("x", 72), RoleWorker, "", ""); err != nil {
		t.Fatalf("72-byte password rejected: %v", err)
	}
}

func TestEnsureOwnerWith72BytePassword(t *testing.T) {
	t.Setenv("OWNER_PASSWORD", strings.Repeat("p", 72))
	as := testAuthStore(t)
	if _, _, ok := as.Authenticate("owner", strings.Repeat("p", 72)); !ok {
		t.Fatal("owner with 72-byte password cannot authenticate")
	}
}

func TestSanitizeAuthStrKeepsRunesWhole(t *testing.T) {
	nick := strings.Repeat("a", 79) + "é"
	got := sanitizeAuthStr(nick, 80)
	if !utf8.ValidString(got) {
		t.Fatalf("truncation split a rune: %q", got)
	}
	if n := utf8.RuneCountInString(got); n != 80 {
		t.Fatalf("rune count = %d, want 80", n)
	}
	if got := sanitizeAuthStr(strings.Repeat("é", 30), 10); utf8.RuneCountInString(got) != 10 {
		t.Fatalf("rune truncation = %q", got)
	}
}

func TestEnforceOriginOnLogin(t *testing.T) {
	as := testAuthStore(t)
	if _, err := as.CreateUser("origin-user", "senha123", RoleWorker, "", ""); err != nil {
		t.Fatal(err)
	}
	login := func(origin string) int {
		r := httptest.NewRequest(http.MethodPost, "http://panel.example/api/login", strings.NewReader(`{"login":"origin-user","password":"senha123"}`))
		r.Host = "panel.example"
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handleLogin(as)(rec, r)
		return rec.Code
	}
	if code := login("https://evil.example"); code != http.StatusForbidden {
		t.Fatalf("foreign origin login = %d", code)
	}
	if code := login("http://panel.example"); code != http.StatusOK {
		t.Fatalf("same origin login = %d", code)
	}
	if code := login(""); code != http.StatusOK {
		t.Fatalf("CLI login = %d", code)
	}
}

func TestListUsersRaceWithSetCanTeam(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("racer", "senha123", RoleWorker, "", "")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		for i := 0; i < 500; i++ {
			as.SetCanTeam(u.ID, i%2 == 0)
		}
		close(done)
	}()
	for i := 0; i < 500; i++ {
		for _, usr := range as.ListUsers() {
			_ = usr.CanTeam
			_ = usr.Nick
		}
	}
	<-done
}
