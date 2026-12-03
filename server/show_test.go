package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// onePixelPNG is a valid 1x1 PNG so the decode check passes.
const onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="

func callAs(t *testing.T, token, method, path string, body []byte, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", contentType)
	}
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	w := httptest.NewRecorder()
	return w
}

func TestUpdateProfileValidatesAndPersists(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := as.UpdateProfile(u.ID, "Novo Nome", "colhendo", "USD", 12345); err != nil {
		t.Fatalf("valid update rejected: %v", err)
	}
	reloaded := NewAuthStore("data/users.json", nil)
	got, ok := reloaded.GetByID(u.ID)
	if !ok {
		t.Fatal("user disappeared after reload")
	}
	if got.Nick != "Novo Nome" || got.Phrase != "colhendo" || got.Currency != "USD" || got.Amount != 12345 {
		t.Fatalf("profile not persisted: %+v", got)
	}
	if err := as.UpdateProfile(u.ID, "", "", "GBP", 0); err == nil {
		t.Fatal("invalid currency accepted")
	}
	if err := as.UpdateProfile(u.ID, "", "", "BRL", -1); err == nil {
		t.Fatal("negative amount accepted")
	}
	if err := as.UpdateProfile(u.ID, "", "", "BRL", 1_000_000_000_01); err == nil {
		t.Fatal("overflow amount accepted")
	}
}

func TestAvatarExtSniffsMagic(t *testing.T) {
	png, _ := base64.StdEncoding.DecodeString(onePixelPNG)
	if ext, ok := avatarExt(png); !ok || ext != ".png" {
		t.Fatalf("png sniff = %q %v", ext, ok)
	}
	jpeg := append([]byte{0xff, 0xd8, 0xff, 0xe0}, bytes.Repeat([]byte{0}, 32)...)
	if ext, ok := avatarExt(jpeg); !ok || ext != ".jpg" {
		t.Fatalf("jpeg sniff = %q %v", ext, ok)
	}
	if _, ok := avatarExt([]byte("GIF89a...")); ok {
		t.Fatal("gif accepted")
	}
}

func TestAvatarUploadRejectsAndStores(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, ok := as.Authenticate("op1", "senha123")
	if !ok {
		t.Fatal("authenticate failed")
	}
	h := handleAvatarUpload(as)

	encode := func(name string, data []byte) (*bytes.Buffer, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("avatar", name)
		_, _ = fw.Write(data)
		_ = mw.Close()
		return &buf, mw.FormDataContentType()
	}

	png, _ := base64.StdEncoding.DecodeString(onePixelPNG)
	body, ct := encode("foto.png", png)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/profile/avatar", body)
	r.Header.Set("Content-Type", ct)
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	h(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("upload = %d %s", w.Code, w.Body)
	}
	if _, ok := findAvatar(u.ID); !ok {
		t.Fatal("avatar file missing")
	}

	body, ct = encode("foto.gif", []byte("GIF89a-not-really"))
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/api/profile/avatar", body)
	r.Header.Set("Content-Type", ct)
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	h(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("gif upload = %d %s", w.Code, w.Body)
	}

	var big bytes.Buffer
	mw := multipart.NewWriter(&big)
	fw, _ := mw.CreateFormFile("avatar", "big.png")
	_, _ = fw.Write(append(png, bytes.Repeat([]byte{0}, 2<<20)...))
	_ = mw.Close()
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/api/profile/avatar", &big)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	h(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("big upload = %d %s", w.Code, w.Body)
	}
}

func TestShowStatsFiltersWorkerDevices(t *testing.T) {
	as := testAuthStore(t)
	if _, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := as.CreateUser("admin1", "senha123", RoleAdmin, "adm", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := as.CreateUser("vb1", "senha123", RoleVbiver, "vb", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := as.CreateUser("tf1", "senha123", RoleTrafer, "tf", ""); err != nil {
		t.Fatal(err)
	}
	hub := NewHub(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	hub.mu.Lock()
	hub.devices["a"] = &Device{Uid: "a", WorkerNick: "op1", Banks: []string{"Nubank", "Itaú"}}
	hub.devices["b"] = &Device{Uid: "b", WorkerNick: "op1", Banks: []string{"Nubank"}}
	hub.devices["c"] = &Device{Uid: "c", WorkerNick: "outro", Banks: []string{"Santander"}}
	hub.devices["h"] = &Device{Uid: "h", WorkerNick: "op1", Banks: []string{"Inter"}, HiddenFrom: []string{"??"}}
	hub.mu.Unlock()
	h := handleShowStats(as, hub)

	fetch := func(login string) *httptest.ResponseRecorder {
		_, token, ok := as.Authenticate(login, "senha123")
		if !ok {
			t.Fatalf("authenticate %s", login)
		}
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/show", nil)
		r.AddCookie(&http.Cookie{Name: "session", Value: token})
		h(w, r)
		return w
	}

	w := fetch("op1")
	if w.Code != http.StatusOK {
		t.Fatalf("worker show = %d %s", w.Code, w.Body)
	}
	var body struct {
		Total int `json:"devices_total"`
		Banks []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"banks"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Total != 3 {
		t.Fatalf("worker total = %d, want 3", body.Total)
	}
	if len(body.Banks) == 0 || body.Banks[0].Name != "Nubank" || body.Banks[0].Count != 2 {
		t.Fatalf("worker banks = %+v", body.Banks)
	}
	if strings.Contains(w.Body.String(), "Santander") {
		t.Fatal("worker sees another worker's bank")
	}

	w = fetch("admin1")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"devices_total":4`) {
		t.Fatalf("admin show = %d %s", w.Code, w.Body)
	}
	w = fetch("vb1")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"devices_total":4`) {
		t.Fatalf("vbiver show = %d %s", w.Code, w.Body)
	}
	w = fetch("tf1")
	if w.Code != http.StatusForbidden {
		t.Fatalf("trafer show = %d", w.Code)
	}
}

func TestLogsStayStaffOnlyForTeamWorker(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	as.SetCanTeam(u.ID, true)
	as.SetTeamID(u.ID, "team-1")
	_, token, ok := as.Authenticate("op1", "senha123")
	if !ok {
		t.Fatal("authenticate failed")
	}
	h := handleGetLogs(as, NewLogStore("data/logs.json"), NewTeamStore("data/teams.json"))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/logs", nil)
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	h(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("team worker logs = %d %s", w.Code, w.Body)
	}
}

func TestRenameKeepsOldDevicesVisible(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	hub := NewHub(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	hub.devices["old"] = &Device{Uid: "old", WorkerNick: "op1"}
	if err := as.UpdateProfile(u.ID, "Novo", "", "BRL", 0); err != nil {
		t.Fatal(err)
	}
	updated, _ := as.GetByID(u.ID)
	if !workerOwnsDevice(updated, hub.devices["old"]) {
		t.Fatal("old device became invisible after rename")
	}
	hub.RenameWorker("op1", "Novo")
	if hub.devices["old"].WorkerNick != "Novo" {
		t.Fatalf("WorkerNick = %q", hub.devices["old"].WorkerNick)
	}
}

func TestProfileAvatarExposesServedURL(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("data/avatars", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("data/avatars", u.ID+".png"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if got := avatarURLFor(u.ID); !strings.HasPrefix(got, "/api/avatars/"+u.ID) {
		t.Fatalf("avatar URL = %q", got)
	}
	if got := avatarURLFor("missing"); got != "" {
		t.Fatalf("missing avatar = %q", got)
	}
}

func TestProfilePatchKeepsCurrencyWhenOmitted(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := as.UpdateProfile(u.ID, "", "", "USD", 700); err != nil {
		t.Fatal(err)
	}
	_, token, ok := as.Authenticate("op1", "senha123")
	if !ok {
		t.Fatal("authenticate failed")
	}
	h := handleUpdateProfile(as, NewHub(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPatch, "/api/profile", strings.NewReader(`{"phrase":"oi"}`))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	h(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"currency":"USD"`) {
		t.Fatalf("patch = %d %s", w.Code, w.Body)
	}
	if !strings.Contains(w.Body.String(), `"amount_cents":700`) {
		t.Fatalf("amount lost: %s", w.Body)
	}
}

func TestPresetAvatarCopiesBuiltinAndRejectsUnknown(t *testing.T) {
	as := testAuthStore(t)
	u, err := as.CreateUser("op1", "senha123", RoleWorker, "op1", "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, ok := as.Authenticate("op1", "senha123")
	if !ok {
		t.Fatal("authenticate failed")
	}
	t.Cleanup(func() { removeAvatar(u.ID) })
	h := handlePresetAvatar(as)
	call := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodPost, "/api/profile/avatar/preset", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "session", Value: token})
		h(w, r)
		return w
	}
	w := call(`{"name":"rat-2.png"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("preset = %d %s", w.Code, w.Body)
	}
	data, err := os.ReadFile(filepath.Join("data/avatars", u.ID+".png"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := avatarExt(data); !ok {
		t.Fatal("stored preset is not a PNG")
	}
	updated, _ := as.GetByID(u.ID)
	if updated.Avatar != u.ID+".png" {
		t.Fatalf("avatar field = %q", updated.Avatar)
	}
	if w := call(`{"name":"rat-9.png"}`); w.Code != http.StatusNotFound {
		t.Fatalf("unknown preset = %d", w.Code)
	}
}
