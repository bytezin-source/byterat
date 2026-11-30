package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Invite is a ByteRat invitation record.
type Invite struct {
	Code      string `json:"code"`
	Role      string `json:"role"`
	Theme     string `json:"theme,omitempty"` // "default", "skeet", "cyber", "terminal"
	Note      string `json:"note"`
	MaxUses   int    `json:"max_uses"`   // 0 = unlimited
	UsedCount int    `json:"used_count"` // number of times used
	ExpiresAt int64  `json:"expires_at"` // unix timestamp (0 = never expires)
	CreatedAt int64  `json:"created_at"`
	CreatedBy string `json:"created_by"`
	Active    bool   `json:"active"`
	TeamID    string `json:"team_id,omitempty"` // when set, the invite targets a specific team
}

// InviteStore is a concurrency-safe invite store persisted to data/invites.json.
type InviteStore struct {
	mu      sync.RWMutex
	invites []*Invite
	byCode  map[string]*Invite
	file    string
}

func NewInviteStore(file string) *InviteStore {
	_ = os.MkdirAll("data", 0755)
	store := &InviteStore{
		byCode: make(map[string]*Invite),
		file:   file,
	}
	store.load()
	return store
}

func (s *InviteStore) load() {
	data, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var list []*Invite
	if json.Unmarshal(data, &list) != nil {
		return
	}
	for _, inv := range list {
		s.invites = append(s.invites, inv)
		s.byCode[strings.ToUpper(inv.Code)] = inv
	}
}

func (s *InviteStore) saveLocked() {
	data, err := json.MarshalIndent(s.invites, "", "  ")
	if err != nil {
		return
	}
	tmp := s.file + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, s.file)
	}
}

func generateInviteCode() string {
	// 8 random bytes (64 bits): a 32-bit code is brute-forceable through the
	// public /api/invite/info endpoint.
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	part1 := strings.ToUpper(hex.EncodeToString(b[:4]))
	part2 := strings.ToUpper(hex.EncodeToString(b[4:]))
	return fmt.Sprintf("brt-%s-%s", part1, part2)
}

func (s *InviteStore) CreateInvite(role, theme, note string, maxUses int, expiresInDays int, createdBy string) (*Invite, error) {
	validRoles := map[string]bool{RoleAdmin: true, RoleWorker: true, RoleVbiver: true, RoleTrafer: true}
	if role == "" {
		role = RoleWorker
	}
	if !validRoles[role] {
		return nil, fmt.Errorf("função inválida: %s", role)
	}

	validThemes := map[string]bool{"default": true, "skeet": true, "cyber": true, "terminal": true, "crimson": true, "midnight": true}
	theme = strings.ToLower(strings.TrimSpace(theme))
	if !validThemes[theme] {
		theme = "default"
	}

	note = sanitizeAuthStr(note, 120)
	if maxUses < 0 {
		maxUses = 0
	}

	var expiresAt int64
	if expiresInDays > 0 {
		expiresAt = time.Now().Add(time.Duration(expiresInDays) * 24 * time.Hour).Unix()
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var code string
	for i := 0; i < 10; i++ {
		c := generateInviteCode()
		if _, exists := s.byCode[c]; !exists {
			code = c
			break
		}
	}
	if code == "" {
		code = fmt.Sprintf("brt-%d", time.Now().UnixNano())
	}

	inv := &Invite{
		Code:      code,
		Role:      role,
		Theme:     theme,
		Note:      note,
		MaxUses:   maxUses,
		UsedCount: 0,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().Unix(),
		CreatedBy: createdBy,
		Active:    true,
	}

	s.invites = append(s.invites, inv)
	s.byCode[strings.ToUpper(code)] = inv
	s.saveLocked()

	cp := *inv
	return &cp, nil
}

func (s *InviteStore) ListInvites() []Invite {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Invite, len(s.invites))
	for i, inv := range s.invites {
		out[i] = *inv
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

func (s *InviteStore) GetInvite(code string) (Invite, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	inv, ok := s.byCode[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return Invite{}, false
	}
	return *inv, true
}

func (s *InviteStore) DeleteInvite(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cleanCode := strings.ToUpper(strings.TrimSpace(code))
	inv, ok := s.byCode[cleanCode]
	if !ok {
		return fmt.Errorf("convite não encontrado")
	}
	delete(s.byCode, cleanCode)
	for i, it := range s.invites {
		if strings.EqualFold(it.Code, code) {
			s.invites = append(s.invites[:i], s.invites[i+1:]...)
			break
		}
	}
	inv.Active = false
	s.saveLocked()
	return nil
}

func (s *InviteStore) ValidateInvite(code string) (Invite, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cleanCode := strings.ToUpper(strings.TrimSpace(code))
	inv, ok := s.byCode[cleanCode]
	if !ok || !inv.Active {
		return Invite{}, fmt.Errorf("convite inválido ou removido")
	}
	if inv.ExpiresAt > 0 && time.Now().Unix() > inv.ExpiresAt {
		return Invite{}, fmt.Errorf("o convite expirou")
	}
	if inv.MaxUses > 0 && inv.UsedCount >= inv.MaxUses {
		return Invite{}, fmt.Errorf("limite de ativações deste convite esgotado")
	}
	return *inv, nil
}

func (s *InviteStore) UseInvite(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cleanCode := strings.ToUpper(strings.TrimSpace(code))
	inv, ok := s.byCode[cleanCode]
	if !ok || !inv.Active {
		return fmt.Errorf("convite inválido")
	}
	if inv.ExpiresAt > 0 && time.Now().Unix() > inv.ExpiresAt {
		return fmt.Errorf("o convite expirou")
	}
	if inv.MaxUses > 0 && inv.UsedCount >= inv.MaxUses {
		return fmt.Errorf("limite de ativações esgotado")
	}
	inv.UsedCount++
	s.saveLocked()
	return nil
}

// ConsumeInvite validates and increments the use count in one critical
// section, so two concurrent accepts cannot both pass a max_uses=1 invite.
// The returned value is a copy; the handler may Release it if user creation
// fails for an unrelated reason.
func (s *InviteStore) ConsumeInvite(code string) (Invite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cleanCode := strings.ToUpper(strings.TrimSpace(code))
	inv, ok := s.byCode[cleanCode]
	if !ok || !inv.Active {
		return Invite{}, fmt.Errorf("convite inválido ou removido")
	}
	if inv.ExpiresAt > 0 && time.Now().Unix() > inv.ExpiresAt {
		return Invite{}, fmt.Errorf("o convite expirou")
	}
	if inv.MaxUses > 0 && inv.UsedCount >= inv.MaxUses {
		return Invite{}, fmt.Errorf("limite de ativações deste convite esgotado")
	}
	inv.UsedCount++
	s.saveLocked()
	return *inv, nil
}

func (s *InviteStore) ReleaseInvite(code string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, ok := s.byCode[strings.ToUpper(strings.TrimSpace(code))]
	if ok && inv.UsedCount > 0 {
		inv.UsedCount--
		s.saveLocked()
	}
}

// CreateInviteForTeam creates an invite bound to a team.
func (s *InviteStore) CreateInviteForTeam(role string, maxUses, expiresInDays int, createdBy, teamID string) (*Invite, error) {
	validRoles := map[string]bool{RoleWorker: true, RoleVbiver: true, RoleTrafer: true}
	if role == "" {
		role = RoleWorker
	}
	if !validRoles[role] {
		return nil, fmt.Errorf("função inválida: %s", role)
	}
	if maxUses < 0 {
		maxUses = 0
	}
	var expiresAt int64
	if expiresInDays > 0 {
		expiresAt = time.Now().Add(time.Duration(expiresInDays) * 24 * time.Hour).Unix()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var code string
	for i := 0; i < 10; i++ {
		c := generateInviteCode()
		if _, exists := s.byCode[c]; !exists {
			code = c
			break
		}
	}
	if code == "" {
		code = fmt.Sprintf("brt-%d", time.Now().UnixNano())
	}
	inv := &Invite{
		Code:      code,
		Role:      role,
		Theme:     "default",
		MaxUses:   maxUses,
		ExpiresAt: expiresAt,
		CreatedAt: time.Now().Unix(),
		CreatedBy: createdBy,
		Active:    true,
		TeamID:    teamID,
	}
	s.invites = append(s.invites, inv)
	s.byCode[strings.ToUpper(code)] = inv
	s.saveLocked()
	cp := *inv
	return &cp, nil
}

// HTTP handlers for invites

// handleListInvites GET /api/invites (owner only)
func handleListInvites(store *InviteStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		writeJSON(w, http.StatusOK, store.ListInvites())
	})
}

// handleCreateInvite POST /api/invites (owner only)
func handleCreateInvite(store *InviteStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		var req struct {
			Role          string `json:"role"`
			Theme         string `json:"theme"`
			Note          string `json:"note"`
			MaxUses       int    `json:"max_uses"`
			ExpiresInDays int    `json:"expires_in_days"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "JSON inválido"})
			return
		}
		inv, err := store.CreateInvite(req.Role, req.Theme, req.Note, req.MaxUses, req.ExpiresInDays, u.ID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, inv)
	})
}

// handleDeleteInvite DELETE /api/invites/{code} (owner only)
func handleDeleteInvite(store *InviteStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "apenas o proprietário"})
			return
		}
		code := r.PathValue("code")
		if err := store.DeleteInvite(code); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// handleInviteInfo GET /api/invite/info?code=... (public)
func handleInviteInfo(store *InviteStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !inviteInfoLimiter.allow(extractClientIP(r)) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"valid": false, "error": "muitas consultas, aguarde"})
			return
		}
		code := strings.TrimSpace(r.URL.Query().Get("code"))
		if code == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"valid": false, "error": "código do convite obrigatório"})
			return
		}
		inv, err := store.ValidateInvite(code)
		if err != nil {
			writeJSON(w, http.StatusOK, map[string]any{
				"valid": false,
				"error": err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"valid":      true,
			"code":       inv.Code,
			"role":       inv.Role,
			"theme":      inv.Theme,
			"note":       inv.Note,
			"max_uses":   inv.MaxUses,
			"used_count": inv.UsedCount,
			"expires_at": inv.ExpiresAt,
			"created_at": inv.CreatedAt,
		})
	}
}

// handleAcceptInvite POST /api/invite/accept (public)
func handleAcceptInvite(store *InviteStore, auth *AuthStore, ts *TeamStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !auth.enforceOrigin(w, r) {
			return
		}
		if !inviteAcceptLimiter.allow(extractClientIP(r)) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "muitas tentativas, aguarde"})
			return
		}
		var req struct {
			Code     string `json:"code"`
			Login    string `json:"login"`
			Password string `json:"password"`
			Nick     string `json:"nick"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "requisição inválida"})
			return
		}
		req.Code = strings.TrimSpace(req.Code)
		req.Login = strings.TrimSpace(req.Login)
		req.Nick = strings.TrimSpace(req.Nick)

		if req.Code == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "código do convite obrigatório"})
			return
		}
		if req.Login == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "informe o login"})
			return
		}
		if len(req.Password) < 4 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "a senha deve ter pelo menos 4 caracteres"})
			return
		}
		if req.Nick == "" {
			req.Nick = req.Login
		}

		inv, err := store.ConsumeInvite(req.Code)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		// Create the user with the role from the invite. Give the use back on
		// failure so a duplicate login does not burn an activation.
		createdUser, err := auth.CreateUser(req.Login, req.Password, inv.Role, req.Nick, "invite:"+inv.Code)
		if err != nil {
			store.ReleaseInvite(req.Code)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		// When the invite is team-bound, add the user to the team
		if inv.TeamID != "" && ts != nil {
			auth.SetTeamID(createdUser.ID, inv.TeamID)
			ts.AddMember(inv.TeamID, createdUser.ID)
		}

		// Automatically sign the new user in and set the session cookie. Use the
		// stored (sanitized) login: the typed one may have been truncated.
		_, token, ok := auth.Authenticate(createdUser.Login, req.Password)
		if ok {
			http.SetCookie(w, &http.Cookie{
				Name:     "session",
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				Secure:   cookieSecure(r),
				SameSite: http.SameSiteLaxMode,
				MaxAge:   30 * 24 * 3600,
			})
		}

		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"redirect": "/",
			"user":     toPublic(createdUser),
		})
	}
}
