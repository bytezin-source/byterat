package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	RoleOwner  = "owner"
	RoleAdmin  = "admin"
	RoleWorker = "worker"
	RoleVbiver = "vbiver"
	RoleTrafer = "trafer"
)

// User is a panel user record.
type User struct {
	ID        string   `json:"id"`
	Login     string   `json:"login"`
	PassHash  string   `json:"pass_hash"`
	Role      string   `json:"role"`
	Nick      string   `json:"nick"`
	CreatedAt int64    `json:"created_at"`
	CreatedBy string   `json:"created_by,omitempty"`
	CanTeam   bool     `json:"can_team,omitempty"`
	TeamID    string   `json:"team_id,omitempty"`
	Avatar    string   `json:"avatar,omitempty"`
	PrevNicks []string `json:"prev_nicks,omitempty"`
	Phrase    string   `json:"phrase,omitempty"`
	Amount    int64    `json:"amount_cents,omitempty"`
	Currency  string   `json:"currency,omitempty"`
}

type authSession struct {
	UserID    string
	ExpiresAt time.Time
}

// AuthStore holds users and login sessions. It is safe for concurrent use.
type loginAttempt struct {
	count int
	until time.Time
}

type AuthStore struct {
	mu       sync.RWMutex
	users    []*User
	byID     map[string]*User
	byLogin  map[string]*User
	sessions map[string]*authSession
	file     string
	cfg      *ConfigStore

	attemptMu sync.Mutex
	attempts  map[string]*loginAttempt
}

type ctxUserKey struct{}

func NewAuthStore(file string, cfg *ConfigStore) *AuthStore {
	_ = os.MkdirAll("data", 0755)
	as := &AuthStore{
		byID:     make(map[string]*User),
		byLogin:  make(map[string]*User),
		sessions: make(map[string]*authSession),
		file:     file,
		cfg:      cfg,
		attempts: make(map[string]*loginAttempt),
	}
	as.load()
	as.ensureOwner()
	return as
}

func (as *AuthStore) load() {
	data, err := os.ReadFile(as.file)
	if err != nil {
		return
	}
	var users []*User
	if json.Unmarshal(data, &users) != nil {
		return
	}
	for _, u := range users {
		as.users = append(as.users, u)
		as.byID[u.ID] = u
		as.byLogin[u.Login] = u
	}
}

func (as *AuthStore) saveLocked() {
	data, err := json.MarshalIndent(as.users, "", "  ")
	if err != nil {
		return
	}
	tmp := as.file + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, as.file)
	}
}

func (as *AuthStore) ensureOwner() {
	as.mu.Lock()
	defer as.mu.Unlock()
	for _, u := range as.users {
		if u.Role == RoleOwner {
			return
		}
	}
	// Password comes from OWNER_PASSWORD on first run; otherwise a random one
	// is generated and printed once, so the source has no fixed credential.
	pass := strings.TrimSpace(os.Getenv("OWNER_PASSWORD"))
	generated := false
	if pass == "" {
		pass = authRandHex(12)
		generated = true
	}
	if len(pass) > 72 {
		log.Fatalf("OWNER_PASSWORD tem %d bytes; o bcrypt aceita no máximo 72", len(pass))
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(pass), 12)
	if err != nil {
		log.Fatalf("gerar hash do proprietário: %v", err)
	}
	u := &User{
		ID:        authRandHex(8),
		Login:     "owner",
		PassHash:  string(hash),
		Role:      RoleOwner,
		Nick:      "Proprietário",
		CreatedAt: time.Now().Unix(),
	}
	as.users = append(as.users, u)
	as.byID[u.ID] = u
	as.byLogin[u.Login] = u
	as.saveLocked()
	if generated {
		log.Printf("owner provisioned with a generated password: %s", pass)
	}
}

func authRandHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Authenticate verifies login and password, then creates a session token.
func (as *AuthStore) Authenticate(login, password string) (*User, string, bool) {
	as.mu.RLock()
	u, ok := as.byLogin[login]
	if ok {
		u = u.clone()
	}
	as.mu.RUnlock()
	if !ok {
		bcrypt.CompareHashAndPassword([]byte(dummyPassHash), []byte(password)) // equalize timing
		return nil, "", false
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PassHash), []byte(password)) != nil {
		return nil, "", false
	}
	token := authRandHex(32)
	as.mu.Lock()
	now := time.Now()
	for tok, sess := range as.sessions {
		if now.After(sess.ExpiresAt) {
			delete(as.sessions, tok)
		}
	}
	as.sessions[token] = &authSession{
		UserID:    u.ID,
		ExpiresAt: now.Add(30 * 24 * time.Hour),
	}
	as.mu.Unlock()
	return u, token, true
}

// dummyPassHash is a real bcrypt hash so unknown logins still pay the same
// derivation cost as existing ones.
const dummyPassHash = "$2a$12$Wn3uy9lmtPVMZRKvZnSo1.kaWVplKnRtwYhVQoPaHa6WMLJ05t2ta"

// Throttled reports whether a login key is temporarily blocked and for how
// long. Call before verifying the password.
func (as *AuthStore) Throttled(key string) (bool, time.Duration) {
	as.attemptMu.Lock()
	defer as.attemptMu.Unlock()
	a := as.attempts[key]
	if a == nil {
		return false, 0
	}
	left := time.Until(a.until)
	if left <= 0 {
		delete(as.attempts, key)
		return false, 0
	}
	if a.count >= 6 {
		return true, left
	}
	return false, 0
}

// RecordFailure starts or extends a 10-minute failure window.
func (as *AuthStore) RecordFailure(key string) {
	as.attemptMu.Lock()
	defer as.attemptMu.Unlock()
	// A scan with fresh logins would otherwise grow this map forever.
	if len(as.attempts) > 1024 {
		now := time.Now()
		for k, v := range as.attempts {
			if now.After(v.until) {
				delete(as.attempts, k)
			}
		}
		for k := range as.attempts {
			if len(as.attempts) <= 1024 {
				break
			}
			delete(as.attempts, k)
		}
	}
	a := as.attempts[key]
	if a == nil || time.Now().After(a.until) {
		as.attempts[key] = &loginAttempt{count: 1, until: time.Now().Add(10 * time.Minute)}
		return
	}
	a.count++
}

func (as *AuthStore) ClearFailures(key string) {
	as.attemptMu.Lock()
	delete(as.attempts, key)
	as.attemptMu.Unlock()
}

// GetByToken returns the user owning a session token.
func (as *AuthStore) GetByToken(token string) (*User, bool) {
	if token == "" {
		return nil, false
	}
	as.mu.RLock()
	sess, ok := as.sessions[token]
	as.mu.RUnlock()
	if !ok || time.Now().After(sess.ExpiresAt) {
		return nil, false
	}
	as.mu.RLock()
	u, ok := as.byID[sess.UserID]
	if ok {
		u = u.clone()
	}
	as.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return u, true
}

func (as *AuthStore) Logout(token string) {
	as.mu.Lock()
	delete(as.sessions, token)
	as.mu.Unlock()
}

// clone returns a snapshot so handlers can marshal outside the store lock.
func (u *User) clone() *User {
	cp := *u
	return &cp
}

func (as *AuthStore) GetByID(id string) (*User, bool) {
	as.mu.RLock()
	defer as.mu.RUnlock()
	u, ok := as.byID[id]
	if !ok {
		return nil, false
	}
	return u.clone(), true
}

func (as *AuthStore) ListUsers() []*User {
	as.mu.RLock()
	defer as.mu.RUnlock()
	out := make([]*User, 0, len(as.users))
	for _, u := range as.users {
		out = append(out, u.clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt < out[j].CreatedAt })
	return out
}

func (as *AuthStore) CreateUser(login, password, role, nick, createdByID string) (*User, error) {
	login = strings.TrimSpace(login)
	if utf8.RuneCountInString(login) > 50 {
		return nil, fmt.Errorf("login: no máximo 50 caracteres")
	}
	login = sanitizeAuthStr(login, 50)
	nick = sanitizeAuthStr(nick, 80)
	if login == "" {
		return nil, fmt.Errorf("login obrigatório")
	}
	if len(password) < 4 || len(password) > 72 {
		return nil, fmt.Errorf("senha: 4 a 72 caracteres (o bcrypt limita a 72 bytes)")
	}
	validRoles := map[string]bool{RoleOwner: true, RoleAdmin: true, RoleWorker: true, RoleVbiver: true, RoleTrafer: true}
	if !validRoles[role] {
		return nil, fmt.Errorf("função inválida: %s", role)
	}
	if nick == "" {
		nick = login
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return nil, err
	}
	as.mu.Lock()
	defer as.mu.Unlock()
	if _, exists := as.byLogin[login]; exists {
		return nil, fmt.Errorf("login já em uso")
	}
	u := &User{
		ID:        authRandHex(8),
		Login:     login,
		PassHash:  string(hash),
		Role:      role,
		Nick:      nick,
		CreatedAt: time.Now().Unix(),
		CreatedBy: createdByID,
	}
	as.users = append(as.users, u)
	as.byID[u.ID] = u
	as.byLogin[u.Login] = u
	as.saveLocked()
	return u, nil
}

func (as *AuthStore) DeleteUser(id string) error {
	as.mu.Lock()
	defer as.mu.Unlock()
	u, ok := as.byID[id]
	if !ok {
		return fmt.Errorf("usuário não encontrado")
	}
	if u.Role == RoleOwner {
		return fmt.Errorf("não é possível excluir o proprietário")
	}
	delete(as.byID, id)
	delete(as.byLogin, u.Login)
	for i, usr := range as.users {
		if usr.ID == id {
			as.users = append(as.users[:i], as.users[i+1:]...)
			break
		}
	}
	as.saveLocked()
	return nil
}

// UpdateProfile changes the self-service profile fields. Empty nick keeps the
// current one; amount is in cents to avoid float drift.
func (as *AuthStore) UpdateProfile(id, nick, phrase, currency string, amount int64) error {
	as.mu.Lock()
	defer as.mu.Unlock()
	u, ok := as.byID[id]
	if !ok {
		return fmt.Errorf("usuário não encontrado")
	}
	if nick != "" {
		cleaned := sanitizeAuthStr(strings.TrimSpace(nick), 40)
		if cleaned != u.Nick {
			// Devices bake WorkerNick into the APK and keep reporting it after
			// a rename; prev_nicks keeps those devices visible to the owner.
			if u.Nick != "" {
				u.PrevNicks = append(u.PrevNicks, u.Nick)
			}
			if len(u.PrevNicks) > 10 {
				u.PrevNicks = u.PrevNicks[len(u.PrevNicks)-10:]
			}
			u.Nick = cleaned
		}
	}
	u.Phrase = sanitizeAuthStr(strings.TrimSpace(phrase), 120)
	if currency == "" {
		currency = "BRL"
	}
	switch currency {
	case "BRL", "USD", "EUR":
		u.Currency = currency
	default:
		return fmt.Errorf("moeda inválida")
	}
	if amount < 0 || amount > 1_000_000_000_00 {
		return fmt.Errorf("valor inválido")
	}
	u.Amount = amount
	as.saveLocked()
	return nil
}

// SetAvatar stores the avatar filename; an empty value removes it.
func (as *AuthStore) SetAvatar(id, name string) {
	as.mu.Lock()
	defer as.mu.Unlock()
	if u, ok := as.byID[id]; ok {
		u.Avatar = name
		as.saveLocked()
	}
}

func (as *AuthStore) SetCanTeam(id string, v bool) {
	as.mu.Lock()
	defer as.mu.Unlock()
	u, ok := as.byID[id]
	if !ok {
		return
	}
	u.CanTeam = v
	as.saveLocked()
}

// SetRole changes a user's panel role; the owner role is unique and never
// assigned here.
func (as *AuthStore) SetRole(id, role string) {
	as.mu.Lock()
	defer as.mu.Unlock()
	u, ok := as.byID[id]
	if !ok {
		return
	}
	u.Role = role
	as.saveLocked()
}

func (as *AuthStore) SetTeamID(userID, teamID string) {
	as.mu.Lock()
	defer as.mu.Unlock()
	u, ok := as.byID[userID]
	if !ok {
		return
	}
	u.TeamID = teamID
	as.saveLocked()
}

func (as *AuthStore) ClearTeamID(userID string) {
	as.mu.Lock()
	defer as.mu.Unlock()
	u, ok := as.byID[userID]
	if !ok {
		return
	}
	u.TeamID = ""
	as.saveLocked()
}

func sanitizeAuthStr(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// tokenFromRequest reads the session token from a cookie or the token query parameter.
func tokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie("session"); err == nil && c.Value != "" {
		return c.Value
	}
	return r.URL.Query().Get("token")
}

// devAutoLoginEnabled enables passwordless access. When set, any request
// without a valid session is served as the owner account. Behind a tunnel the
// client address is always loopback, so this is env-driven, not IP-based.
func devAutoLoginEnabled() bool {
	v, ok := os.LookupEnv("DEV_AUTO_LOGIN")
	if !ok {
		return false
	}
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// DevOwner returns the first owner account, used by the dev auto-login.
// The real account (not a synthetic one) keeps IDs valid for devices,
// invites, teams and audit logs.
func (as *AuthStore) DevOwner() *User {
	as.mu.RLock()
	defer as.mu.RUnlock()
	for _, u := range as.users {
		if u.Role == RoleOwner {
			return u.clone()
		}
	}
	return nil
}

// resolveUser returns the session user, or the owner when devAutoLogin is on.
func (as *AuthStore) resolveUser(r *http.Request) *User {
	if u, ok := as.GetByToken(tokenFromRequest(r)); ok {
		return u
	}
	if devAutoLoginEnabled() {
		return as.DevOwner()
	}
	return nil
}

// Require is the page middleware: redirects to /login when unauthenticated.
func (as *AuthStore) Require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := as.resolveUser(r)
		if u == nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey{}, u)
		next(w, r.WithContext(ctx))
	}
}

// originAllowed reports whether a browser Origin may drive an authenticated
// request. An empty Origin (curl, apps, old browsers) passes. Same-host,
// localhost, a proxy-forwarded host and the configured public/mirror URLs are
// accepted.
func originAllowed(r *http.Request, origin string, extra []string) bool {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		return true
	}
	ou, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(ou.Hostname())
	if host == "" {
		return false
	}
	if strings.EqualFold(ou.Host, r.Host) {
		return true
	}
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	// A reverse proxy may rewrite Host; it still forwards the original one.
	if fh := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); fh != "" {
		if hu, err := url.Parse("//" + fh); err == nil && strings.EqualFold(hu.Hostname(), host) {
			return true
		}
	}
	for _, raw := range extra {
		au, err := url.Parse(strings.TrimSpace(raw))
		if err == nil && strings.EqualFold(au.Hostname(), host) {
			return true
		}
	}
	return false
}

func (as *AuthStore) allowedOriginURLs() []string {
	if as.cfg == nil {
		return nil
	}
	c := as.cfg.Get()
	return append([]string{c.PublicURL}, c.Domains...)
}

// enforceOrigin applies the CSRF origin guard used by API handlers. Empty
// Origin passes so CLI/app clients keep working.
func (as *AuthStore) enforceOrigin(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return true
	}
	// SameSite=Lax already covers modern browsers; this also stops old
	// WebViews and any future GET mutation from a foreign origin.
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "origem cruzada"})
		return false
	}
	if !originAllowed(r, r.Header.Get("Origin"), as.allowedOriginURLs()) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "origem inválida"})
		return false
	}
	return true
}

// RequireJSON is the API middleware: returns 401 JSON instead of a redirect.
func (as *AuthStore) RequireJSON(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !as.enforceOrigin(w, r) {
			return
		}
		u := as.resolveUser(r)
		if u == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "não autenticado"})
			return
		}
		ctx := context.WithValue(r.Context(), ctxUserKey{}, u)
		next(w, r.WithContext(ctx))
	}
}

func userFromCtx(r *http.Request) *User {
	u, _ := r.Context().Value(ctxUserKey{}).(*User)
	return u
}
