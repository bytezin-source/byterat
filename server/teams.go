package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// Team is a group of users.
type Team struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	OwnerID   string   `json:"owner_id"`
	MemberIDs []string `json:"member_ids"`
	CreatedAt int64    `json:"created_at"`
}

// TeamStore is a concurrency-safe team store.
type TeamStore struct {
	mu    sync.RWMutex
	teams []*Team
	byID  map[string]*Team
	file  string
}

func NewTeamStore(file string) *TeamStore {
	_ = os.MkdirAll("data", 0755)
	ts := &TeamStore{byID: make(map[string]*Team), file: file}
	ts.load()
	return ts
}

func (ts *TeamStore) load() {
	data, err := os.ReadFile(ts.file)
	if err != nil {
		return
	}
	var list []*Team
	if json.Unmarshal(data, &list) != nil {
		return
	}
	for _, t := range list {
		ts.teams = append(ts.teams, t)
		ts.byID[t.ID] = t
	}
}

func (ts *TeamStore) saveLocked() {
	data, _ := json.MarshalIndent(ts.teams, "", "  ")
	tmp := ts.file + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, ts.file)
	}
}

// clone snapshots a team (MemberIDs included) for unlocked marshaling.
func (t *Team) clone() *Team {
	cp := *t
	cp.MemberIDs = append([]string(nil), t.MemberIDs...)
	return &cp
}

// GetByOwner returns the owner's team, or nil.
func (ts *TeamStore) GetByOwner(ownerID string) *Team {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	for _, t := range ts.teams {
		if t.OwnerID == ownerID {
			return t.clone()
		}
	}
	return nil
}

// GetByID returns a team by ID.
func (ts *TeamStore) GetByID(id string) (*Team, bool) {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	t, ok := ts.byID[id]
	if !ok {
		return nil, false
	}
	return t.clone(), true
}

// GetByMember returns the team a user belongs to, or nil.
func (ts *TeamStore) GetByMember(memberID string) *Team {
	ts.mu.RLock()
	defer ts.mu.RUnlock()
	for _, t := range ts.teams {
		for _, m := range t.MemberIDs {
			if m == memberID {
				return t.clone()
			}
		}
	}
	return nil
}

// CreateOrRename creates a team or renames an existing one.
func (ts *TeamStore) CreateOrRename(name, ownerID string) (*Team, error) {
	name = sanitizeAuthStr(strings.TrimSpace(name), 80)
	if name == "" {
		return nil, fmt.Errorf("nome da equipe obrigatório")
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	for _, t := range ts.teams {
		if t.OwnerID == ownerID {
			t.Name = name
			ts.saveLocked()
			return t, nil
		}
	}
	team := &Team{
		ID:        authRandHex(8),
		Name:      name,
		OwnerID:   ownerID,
		MemberIDs: []string{ownerID},
		CreatedAt: time.Now().Unix(),
	}
	ts.teams = append(ts.teams, team)
	ts.byID[team.ID] = team
	ts.saveLocked()
	return team, nil
}

// AddMember adds a member to a team (idempotent).
func (ts *TeamStore) AddMember(teamID, memberID string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, ok := ts.byID[teamID]
	if !ok {
		return
	}
	for _, m := range t.MemberIDs {
		if m == memberID {
			return
		}
	}
	t.MemberIDs = append(t.MemberIDs, memberID)
	ts.saveLocked()
}

// RemoveMember removes a member from a team and reports whether it was in it.
func (ts *TeamStore) RemoveMember(teamID, memberID string) bool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, ok := ts.byID[teamID]
	if !ok {
		return false
	}
	for i, m := range t.MemberIDs {
		if m == memberID {
			t.MemberIDs = append(t.MemberIDs[:i], t.MemberIDs[i+1:]...)
			ts.saveLocked()
			return true
		}
	}
	return false
}

// RemoveUser drops a deleted user id from every team.
func (ts *TeamStore) RemoveUser(memberID string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	changed := false
	for _, t := range ts.byID {
		for i, m := range t.MemberIDs {
			if m == memberID {
				t.MemberIDs = append(t.MemberIDs[:i], t.MemberIDs[i+1:]...)
				changed = true
				break
			}
		}
	}
	if changed {
		ts.saveLocked()
	}
}

// MemberNicks returns the set of team member nicks.
func (ts *TeamStore) MemberNicks(teamID string, auth *AuthStore) map[string]bool {
	ts.mu.RLock()
	t, ok := ts.byID[teamID]
	if !ok {
		ts.mu.RUnlock()
		return nil
	}
	ids := make([]string, len(t.MemberIDs))
	copy(ids, t.MemberIDs)
	ts.mu.RUnlock()

	nicks := make(map[string]bool, len(ids))
	for _, id := range ids {
		if u, ok := auth.GetByID(id); ok && u.Nick != "" {
			nicks[u.Nick] = true
		}
	}
	return nicks
}

// ─────────────────────────── HTTP handlers ───────────────────────────────

// POST /api/teams creates or renames a team.
// canManageTeam lets owner/admin use the team UI without a can_team grant.
func canManageTeam(u *User) bool {
	return u.CanTeam || u.Role == RoleOwner || u.Role == RoleAdmin
}

func handleCreateTeam(ts *TeamStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if !canManageTeam(u) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem permissão na equipe"})
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req)
		team, err := ts.CreateOrRename(req.Name, u.ID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		auth.SetTeamID(u.ID, team.ID)
		writeJSON(w, http.StatusOK, team)
	})
}

// GET /api/teams/my returns my team plus its members.
// Works for team admins (can_team=true) and regular members (team_id != "").
func handleGetMyTeam(ts *TeamStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)

		var team *Team
		isMember := false

		if canManageTeam(u) {
			// Team owner: look up by ownerID
			team = ts.GetByOwner(u.ID)
		} else if u.TeamID != "" {
			// Team member: look up by TeamID
			if t, ok := ts.GetByID(u.TeamID); ok {
				team = t
				isMember = true
			}
		} else {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem permissão na equipe"})
			return
		}

		if team == nil {
			writeJSON(w, http.StatusOK, map[string]any{"team": nil, "members": []any{}, "is_member": isMember})
			return
		}

		members := []userPublic{}
		for _, mid := range team.MemberIDs {
			if mid == u.ID {
				continue
			}
			if mu, ok := auth.GetByID(mid); ok {
				members = append(members, toPublic(mu))
			}
		}
		if members == nil {
			members = []userPublic{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"team":      team,
			"members":   members,
			"is_member": isMember,
		})
	})
}

// POST /api/teams/members registers a member directly.
func handleCreateTeamMember(ts *TeamStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if !canManageTeam(u) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem permissão na equipe"})
			return
		}
		team := ts.GetByOwner(u.ID)
		if team == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "crie a equipe primeiro"})
			return
		}
		var req struct {
			Login    string `json:"login"`
			Password string `json:"password"`
			Nick     string `json:"nick"`
			Role     string `json:"role"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req)
		req.Login = strings.TrimSpace(req.Login)
		req.Nick = strings.TrimSpace(req.Nick)
		req.Role = strings.TrimSpace(req.Role)

		validRoles := map[string]bool{RoleWorker: true, RoleVbiver: true, RoleTrafer: true}
		if !validRoles[req.Role] {
			req.Role = RoleWorker
		}

		created, err := auth.CreateUser(req.Login, req.Password, req.Role, req.Nick, u.ID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		auth.SetTeamID(created.ID, team.ID)
		ts.AddMember(team.ID, created.ID)
		writeJSON(w, http.StatusOK, toPublic(created))
	})
}

// DELETE /api/teams/members/{id} removes a member from the team.
func handleDeleteTeamMember(ts *TeamStore, auth *AuthStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if !canManageTeam(u) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem permissão na equipe"})
			return
		}
		team := ts.GetByOwner(u.ID)
		if team == nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "equipe não encontrada"})
			return
		}
		memberID := r.PathValue("id")
		if memberID == u.ID {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "não é possível remover você mesmo da equipe"})
			return
		}
		if !ts.RemoveMember(team.ID, memberID) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "membro não pertence à equipe"})
			return
		}
		auth.ClearTeamID(memberID)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})
}

// POST /api/teams/invite creates a team-bound invite.
func handleCreateTeamInvite(ts *TeamStore, auth *AuthStore, invStore *InviteStore) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if !canManageTeam(u) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem permissão na equipe"})
			return
		}
		team := ts.GetByOwner(u.ID)
		if team == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "crie a equipe primeiro"})
			return
		}
		var req struct {
			Role          string `json:"role"`
			MaxUses       int    `json:"max_uses"`
			ExpiresInDays int    `json:"expires_in_days"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 1<<14)).Decode(&req)
		if req.Role == "" {
			req.Role = RoleWorker
		}

		inv, err := invStore.CreateInviteForTeam(req.Role, req.MaxUses, req.ExpiresInDays, u.ID, team.ID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, inv)
	})
}
