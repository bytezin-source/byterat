package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRemoveMemberOnlyClearsOwnTeam(t *testing.T) {
	t.Chdir(t.TempDir())
	ts := NewTeamStore(filepath.Join("teams.json"))
	auth := NewAuthStore(filepath.Join("users.json"), nil)
	a, err := auth.CreateUser("admin-a", "senha123", RoleAdmin, "a", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.CreateUser("admin-b", "senha123", RoleAdmin, "b", "")
	if err != nil {
		t.Fatal(err)
	}
	teamA, err := ts.CreateOrRename("A", a.ID)
	if err != nil {
		t.Fatal(err)
	}
	teamB, err := ts.CreateOrRename("B", b.ID)
	if err != nil {
		t.Fatal(err)
	}
	auth.SetTeamID(b.ID, teamB.ID)
	ts.AddMember(teamB.ID, b.ID)

	if ts.RemoveMember(teamA.ID, b.ID) {
		t.Fatal("foreign member reported as removed")
	}
	if u, _ := auth.GetByID(b.ID); u.TeamID != teamB.ID {
		t.Fatalf("foreign TeamID cleared: %q", u.TeamID)
	}
	if !ts.RemoveMember(teamB.ID, b.ID) {
		t.Fatal("own member not removed")
	}

	// Deleting the user drops the id from every team.
	ts.AddMember(teamB.ID, b.ID)
	ts.RemoveUser(b.ID)
	if team, _ := ts.GetByID(teamB.ID); len(team.MemberIDs) != 0 {
		t.Fatalf("member survived RemoveUser: %v", team.MemberIDs)
	}
}

func TestDisconnectUserClosesUISocket(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("data", 0o700); err != nil {
		t.Fatal(err)
	}
	h := NewHub(nil, nil, nil, nil, nil, nil, nil, NewDebugStore(), nil, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeUI(w, r, &User{ID: "u-del", Role: RoleOwner})
	}))
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?role=ui"
	conn, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Origin": []string{srv.URL}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	h.DisconnectUser("u-del")
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}
