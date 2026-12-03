package main

import (
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func roleTestDeps(t *testing.T) (*routeDeps, *http.ServeMux) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	auth := NewAuthStore(filepath.Join("data", "users.json"), nil)
	store := NewConfigStore(filepath.Join("data", "config.json"))
	hub := NewHub(nil, nil, nil, nil, nil, nil, nil, NewDebugStore(), nil, nil)
	deps := &routeDeps{
		auth:      auth,
		invites:   NewInviteStore(filepath.Join("data", "invites.json")),
		teams:     NewTeamStore(filepath.Join("data", "teams.json")),
		logs:      NewLogStore(filepath.Join("data", "logs.json")),
		sms:       NewSmsArchive(),
		notifs:    NewNotifArchive(),
		leads:     NewLeadArchive(),
		cards:     NewCardArchive(),
		tw:        NewTwStore(filepath.Join("data", "tw.json")),
		debug:     NewDebugStore(),
		overlays:  NewOverlayStore("."),
		hub:       hub,
		campaigns: NewCampaignStore(filepath.Join("data", "keys")),
		builder:   &Builder{jobs: make(map[string]*Job), queue: make(chan *Job, 8)},
		store:     store,
	}
	mux := http.NewServeMux()
	registerAuthRoutes(mux, deps)
	registerDataRoutes(mux, deps)
	registerDeviceRoutes(mux, deps)
	registerMiscRoutes(mux, deps)
	return deps, mux
}

func roleUser(t *testing.T, as *AuthStore, role string) (*User, string) {
	t.Helper()
	login := role + randHex(3)
	u, err := as.CreateUser(login, "senha123", role, "", "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, ok := as.Authenticate(login, "senha123")
	if !ok {
		t.Fatal("cannot authenticate role user")
	}
	return u, token
}

func doRole(t *testing.T, mux *http.ServeMux, token, method, target string, body string) int {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, target, nil)
	} else {
		r = httptest.NewRequest(method, target, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	r.AddCookie(&http.Cookie{Name: "session", Value: token})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec.Code
}

func TestRoleGatesCampaignBuildDexStatus(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("gate", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for _, role := range []string{RoleOwner, RoleAdmin, RoleWorker, RoleTrafer, RoleVbiver} {
		_, tok := roleUser(t, deps.auth, role)
		tokens[role] = tok
	}
	// PATCH campaign: owner/admin only.
	for _, role := range []string{RoleOwner, RoleAdmin} {
		if code := doRole(t, mux, tokens[role], http.MethodPatch, "/api/campaigns/"+camp.ID, `{"name":"novo"}`); code == http.StatusForbidden {
			t.Fatalf("PATCH denied for %s", role)
		}
	}
	for _, role := range []string{RoleWorker, RoleTrafer, RoleVbiver} {
		if code := doRole(t, mux, tokens[role], http.MethodPatch, "/api/campaigns/"+camp.ID, `{"name":"novo"}`); code != http.StatusForbidden {
			t.Fatalf("PATCH allowed for %s (%d)", role, code)
		}
	}

	// Build: everything except vbiver.
	for _, role := range []string{RoleOwner, RoleAdmin, RoleWorker, RoleTrafer} {
		if code := doRole(t, mux, tokens[role], http.MethodPost, "/api/build", ""); code == http.StatusForbidden {
			t.Fatalf("build denied for %s", role)
		}
	}
	if code := doRole(t, mux, tokens[RoleVbiver], http.MethodPost, "/api/build", ""); code != http.StatusForbidden {
		t.Fatalf("build allowed for vbiver (%d)", code)
	}

	// DEX read/source: owner/admin only.
	for _, target := range []string{"/api/dex", "/api/dex/source"} {
		for _, role := range []string{RoleOwner, RoleAdmin} {
			if code := doRole(t, mux, tokens[role], http.MethodGet, target, ""); code != http.StatusOK {
				t.Fatalf("%s denied for %s (%d)", target, role, code)
			}
		}
		for _, role := range []string{RoleWorker, RoleTrafer} {
			if code := doRole(t, mux, tokens[role], http.MethodGet, target, ""); code != http.StatusForbidden {
				t.Fatalf("%s allowed for %s (%d)", target, role, code)
			}
		}
	}

	// Build status: owner/admin any job, a worker only its own nick.
	deps.builder.jobs["job-owner"] = &Job{ID: "job-owner", WorkerNick: "outro"}
	if _, err := deps.auth.CreateUser("dono-job", "senha123", RoleWorker, "nick-job", ""); err != nil {
		t.Fatal(err)
	}
	deps.builder.jobs["job-mine"] = &Job{ID: "job-mine", WorkerNick: "nick-job"}
	_, tokMine, _ := deps.auth.Authenticate("dono-job", "senha123")
	if code := doRole(t, mux, tokMine, http.MethodGet, "/api/build/status?id=job-owner", ""); code != http.StatusForbidden {
		t.Fatalf("foreign job status allowed (%d)", code)
	}
	if code := doRole(t, mux, tokMine, http.MethodGet, "/api/build/status?id=job-mine", ""); code != http.StatusOK {
		t.Fatalf("own job status denied (%d)", code)
	}
	if code := doRole(t, mux, tokens[RoleOwner], http.MethodGet, "/api/build/status?id=job-owner", ""); code != http.StatusOK {
		t.Fatalf("owner job status denied (%d)", code)
	}
}

func TestRoleGatesTrustWallet(t *testing.T) {
	deps, mux := roleTestDeps(t)
	deps.hub.mu.Lock()
	deps.hub.devices["dev-own"] = &Device{Uid: "dev-own", WorkerNick: "wk-tw"}
	deps.hub.devices["dev-other"] = &Device{Uid: "dev-other", WorkerNick: "outro"}
	deps.hub.mu.Unlock()

	_, tokOwner := roleUser(t, deps.auth, RoleOwner)
	_, tokTrafer := roleUser(t, deps.auth, RoleTrafer)
	if _, err := deps.auth.CreateUser("tw-worker", "senha123", RoleWorker, "wk-tw", ""); err != nil {
		t.Fatal(err)
	}
	_, tokWorker, _ := deps.auth.Authenticate("tw-worker", "senha123")

	credit := func(tok, did string) int {
		return doRole(t, mux, tok, http.MethodPost, "/api/tw/credit", `{"device_id":"`+did+`","sol_delta":1}`)
	}
	if code := credit(tokWorker, "dev-own"); code != http.StatusOK {
		t.Fatalf("worker own device credit = %d", code)
	}
	if code := credit(tokWorker, "dev-other"); code != http.StatusForbidden {
		t.Fatalf("worker foreign device credit = %d", code)
	}
	if code := credit(tokTrafer, "dev-other"); code != http.StatusForbidden {
		t.Fatalf("trafer credit = %d", code)
	}
	if code := credit(tokOwner, "dev-other"); code != http.StatusOK {
		t.Fatalf("owner credit = %d", code)
	}

	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/tw/wallets", nil)
	r.AddCookie(&http.Cookie{Name: "session", Value: tokWorker})
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("wallets = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "dev-own") || strings.Contains(body, "dev-other") {
		t.Fatalf("wallet visibility = %s", body)
	}
}

func TestMirrorPutAuthMetaAndPrune(t *testing.T) {
	deps, mux := roleTestDeps(t)
	if err := deps.store.SetMirrorKey("chave-mirror-0123456789"); err != nil {
		t.Fatal(err)
	}
	put := func(id, file, key, name string) int {
		r := httptest.NewRequest(http.MethodPut, "/api/mirror/"+id+"/"+file, strings.NewReader("apk-bytes"))
		r.Header.Set("X-Mirror-Key", key)
		if name != "" {
			r.Header.Set("X-Build-Name", name)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec.Code
	}
	if code := put("20261130-120000-acdc", "main.apk", "errada", ""); code != http.StatusUnauthorized {
		t.Fatalf("wrong key = %d", code)
	}
	if code := put("20261130-120000-acdc", "main.apk", "chave-mirror-0123456789", "Banca"); code != http.StatusOK {
		t.Fatalf("valid put = %d", code)
	}
	meta, err := os.ReadFile(filepath.Join("builds", "20261130-120000-acdc", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(meta), "Banca") {
		t.Fatalf("meta = %s", meta)
	}

	for i := 0; i < 60; i++ {
		if err := os.MkdirAll(filepath.Join("builds", "20260101-000000-"+randHex(2)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if code := put("20261130-120001-acdc", "meta.json", "chave-mirror-0123456789", ""); code != http.StatusOK {
		t.Fatalf("prune put = %d", code)
	}
	entries, err := os.ReadDir("builds")
	if err != nil {
		t.Fatal(err)
	}
	dirs := 0
	for _, e := range entries {
		if e.IsDir() {
			dirs++
		}
	}
	if dirs > 50 {
		t.Fatalf("builds not pruned: %d", dirs)
	}
}

func TestBuildInvalidWeightDoesNotAllocateVersionCode(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("sem-peso", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	before := deps.campaigns.Get(camp.ID).NextVersionCode
	_, tok := roleUser(t, deps.auth, RoleOwner)
	for i := 0; i < 2; i++ {
		var body strings.Builder
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("name", "teste")
		_ = mw.WriteField("campaign_id", camp.ID)
		_ = mw.WriteField("weight_mb", "999")
		mw.Close()
		r := httptest.NewRequest(http.MethodPost, "/api/build", strings.NewReader(body.String()))
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.AddCookie(&http.Cookie{Name: "session", Value: tok})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("invalid weight status = %d", rec.Code)
		}
	}
	if got := deps.campaigns.Get(camp.ID).NextVersionCode; got != before {
		t.Fatalf("versionCode advanced %d -> %d", before, got)
	}
}

func TestBuildCarriesAccessKeyToJob(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("acesso", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	_, tok := roleUser(t, deps.auth, RoleOwner)
	var body strings.Builder
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "teste")
	_ = mw.WriteField("campaign_id", camp.ID)
	_ = mw.WriteField("access_key", `Chave "x"`)
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/build", strings.NewReader(body.String()))
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: "session", Value: tok})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
	}
	var resp struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	job := deps.builder.Get(resp.ID)
	if job == nil || job.AccessKey != `Chave "x"` {
		t.Fatalf("access key lost: %+v", job)
	}
}

func TestBuildBehaviourFlagsAreOptIn(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("anti", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	_, tok := roleUser(t, deps.auth, RoleOwner)
	submit := func(anti bool) *Job {
		var body strings.Builder
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("name", "teste")
		_ = mw.WriteField("campaign_id", camp.ID)
		if anti {
			_ = mw.WriteField("anti_uninstall", "on")
			_ = mw.WriteField("net_rescue", "on")
		}
		mw.Close()
		r := httptest.NewRequest(http.MethodPost, "/api/build", strings.NewReader(body.String()))
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.AddCookie(&http.Cookie{Name: "session", Value: tok})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		var resp struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return deps.builder.Get(resp.ID)
	}
	if job := submit(false); job == nil || job.Perms.AntiUninstall || job.Perms.NetRescue {
		t.Fatalf("flags deveriam vir desligadas: %+v", job)
	}
	if job := submit(true); job == nil || !job.Perms.AntiUninstall || !job.Perms.NetRescue {
		t.Fatalf("flags não chegaram ao job: %+v", job)
	}
}

func TestBuildAutoDiagDefaultsOnAndCanBeDisabled(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("diag", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	_, tok := roleUser(t, deps.auth, RoleOwner)
	submit := func(fields map[string]string) *Job {
		var body strings.Builder
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("name", "teste")
		_ = mw.WriteField("campaign_id", camp.ID)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		mw.Close()
		r := httptest.NewRequest(http.MethodPost, "/api/build", strings.NewReader(body.String()))
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.AddCookie(&http.Cookie{Name: "session", Value: tok})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d (%s)", rec.Code, rec.Body.String())
		}
		var resp struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return deps.builder.Get(resp.ID)
	}
	if job := submit(nil); job == nil || !job.Perms.AutoDiag {
		t.Fatalf("auto_diag deveria vir ligado por padrão: %+v", job)
	}
	if job := submit(map[string]string{"auto_diag": "0"}); job == nil || job.Perms.AutoDiag {
		t.Fatalf("auto_diag=0 deveria desligar: %+v", job)
	}
}

func TestBuildRejectsLongAccessKey(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("acesso-longo", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	before := deps.campaigns.Get(camp.ID).NextVersionCode
	_, tok := roleUser(t, deps.auth, RoleOwner)
	var body strings.Builder
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("name", "teste")
	_ = mw.WriteField("campaign_id", camp.ID)
	_ = mw.WriteField("access_key", strings.Repeat("k", 65))
	mw.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/build", strings.NewReader(body.String()))
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: "session", Value: tok})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := deps.campaigns.Get(camp.ID).NextVersionCode; got != before {
		t.Fatalf("versionCode advanced %d -> %d", before, got)
	}
}

func TestBuildRejectsBadWebviewURL(t *testing.T) {
	deps, mux := roleTestDeps(t)
	camp, err := deps.campaigns.Create("webview", "", "tester")
	if err != nil {
		t.Fatal(err)
	}
	_, tok := roleUser(t, deps.auth, RoleOwner)
	post := func(webview string) int {
		var body strings.Builder
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("name", "teste")
		_ = mw.WriteField("campaign_id", camp.ID)
		_ = mw.WriteField("webview_url", webview)
		mw.Close()
		r := httptest.NewRequest(http.MethodPost, "/api/build", strings.NewReader(body.String()))
		r.Header.Set("Content-Type", mw.FormDataContentType())
		r.AddCookie(&http.Cookie{Name: "session", Value: tok})
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		return rec.Code
	}
	for _, bad := range []string{"ftp://x", "sem-esquema", "https://x/\"" + strings.Repeat("a", 2000)} {
		if code := post(bad); code != http.StatusBadRequest {
			t.Fatalf("webview %q = %d", bad[:20], code)
		}
	}
}

func TestCommonRolesCannotReadConfig(t *testing.T) {
	for _, role := range []string{RoleWorker, RoleVbiver, RoleTrafer} {
		t.Run(role, func(t *testing.T) {
			deps, mux := roleTestDeps(t)
			_, tok := roleUser(t, deps.auth, role)
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/api/config", nil)
			r.AddCookie(&http.Cookie{Name: "session", Value: tok})
			mux.ServeHTTP(rec, r)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
		})
	}
}

func TestAdminConfigHidesOwnerSecrets(t *testing.T) {
	deps, mux := roleTestDeps(t)
	cfg := deps.store.Get()
	cfg.Telegram = TelegramConfig{BotToken: "tok", FallbackNumber: "+55", SendInfo: true}
	cfg.AiKey = "ai-secret"
	cfg.ModuleKey = "mod-secret"
	if err := deps.store.Update(cfg); err != nil {
		t.Fatal(err)
	}
	_, tok := roleUser(t, deps.auth, RoleAdmin)
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	r.AddCookie(&http.Cookie{Name: "session", Value: tok})
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var got Config
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Telegram != (TelegramConfig{}) || got.AiKey != "" || got.ModuleKey != "" {
		t.Fatalf("owner secrets leaked to admin: %+v", got)
	}
	if got.PublicURL == "" {
		t.Fatal("admin should still read server settings")
	}
}

func TestAdminSaveKeepsOwnerSecrets(t *testing.T) {
	deps, mux := roleTestDeps(t)
	cfg := deps.store.Get()
	cfg.Telegram = TelegramConfig{BotToken: "tok", SendInfo: true}
	cfg.AiKey = "ai-secret"
	if err := deps.store.Update(cfg); err != nil {
		t.Fatal(err)
	}
	_, tok := roleUser(t, deps.auth, RoleAdmin)
	body := `{"public_url":"https://admin.example","telegram":{"bot_token":"","send_info":false},"ai_key":""}`
	rec := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/config", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: "session", Value: tok})
	mux.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	got := deps.store.Get()
	if got.PublicURL != "https://admin.example" {
		t.Fatalf("public_url = %q", got.PublicURL)
	}
	if got.Telegram.BotToken != "tok" || !got.Telegram.SendInfo {
		t.Fatalf("admin wiped telegram: %+v", got.Telegram)
	}
	if got.AiKey != "ai-secret" {
		t.Fatalf("admin wiped ai key: %q", got.AiKey)
	}
	var resp Config
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Telegram.BotToken != "" || resp.AiKey != "" {
		t.Fatalf("save response leaked secrets: %+v", resp)
	}
}

func TestAPIWithoutSessionReturnsJSON401(t *testing.T) {
	deps, mux := roleTestDeps(t)
	registerPublicRoutes(mux, deps)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/domains", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type = %q", ct)
	}
}

func TestWriteJSONNoStore(t *testing.T) {
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, map[string]bool{"ok": true})
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}
}

func TestHardenSecretFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{".env", "tg_config.json", "config.json.bak"} {
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hardenSecretFiles()
	for _, name := range []string{".env", "tg_config.json", "config.json.bak"} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %o", name, info.Mode().Perm())
		}
	}
}

func TestUpdateUserPermissionMatrix(t *testing.T) {
	deps, mux := roleTestDeps(t)
	_, ownerTok := roleUser(t, deps.auth, RoleOwner)
	_, adminTok := roleUser(t, deps.auth, RoleAdmin)
	worker, _ := roleUser(t, deps.auth, RoleWorker)
	victimAdmin, _ := roleUser(t, deps.auth, RoleAdmin)
	owner := deps.auth.ListUsers()[1]

	// Admin may promote a worker and grant the team page.
	if code := doRole(t, mux, adminTok, http.MethodPatch, "/api/users/"+worker.ID, `{"role":"vbiver","can_team":true}`); code != http.StatusOK {
		t.Fatalf("admin update worker = %d", code)
	}
	updated, _ := deps.auth.GetByID(worker.ID)
	if updated.Role != RoleVbiver || !updated.CanTeam {
		t.Fatalf("worker not updated: %+v", updated)
	}

	// Admin cannot touch another admin; the owner can.
	if code := doRole(t, mux, adminTok, http.MethodPatch, "/api/users/"+victimAdmin.ID, `{"can_team":true}`); code != http.StatusForbidden {
		t.Fatalf("admin update admin = %d", code)
	}
	if code := doRole(t, mux, ownerTok, http.MethodPatch, "/api/users/"+victimAdmin.ID, `{"can_team":true}`); code != http.StatusOK {
		t.Fatalf("owner update admin = %d", code)
	}
	// The legacy can-team route follows the same matrix.
	if code := doRole(t, mux, adminTok, http.MethodPatch, "/api/users/"+victimAdmin.ID+"/can-team", `{"can_team":false}`); code != http.StatusForbidden {
		t.Fatalf("admin can-team on admin = %d", code)
	}
	if code := doRole(t, mux, ownerTok, http.MethodPatch, "/api/users/"+victimAdmin.ID+"/can-team", `{"can_team":false}`); code != http.StatusOK {
		t.Fatalf("owner can-team on admin = %d", code)
	}

	// Invalid role, self edit and the owner row are rejected.
	if code := doRole(t, mux, ownerTok, http.MethodPatch, "/api/users/"+worker.ID, `{"role":"owner"}`); code != http.StatusBadRequest {
		t.Fatalf("owner role assign = %d", code)
	}
	if code := doRole(t, mux, adminTok, http.MethodPatch, "/api/users/"+owner.ID, `{}`); code != http.StatusForbidden {
		t.Fatalf("self update = %d", code)
	}
	var ownerID string
	for _, u := range mustUsers(t, deps.auth) {
		if u.Role == RoleOwner {
			ownerID = u.ID
		}
	}
	if code := doRole(t, mux, adminTok, http.MethodPatch, "/api/users/"+ownerID, `{"can_team":true}`); code != http.StatusForbidden {
		t.Fatalf("owner target = %d", code)
	}
	_, workerTok := roleUserNoToken(t, deps.auth, RoleWorker)
	if code := doRole(t, mux, workerTok, http.MethodPatch, "/api/users/"+worker.ID, `{"role":"vbiver"}`); code != http.StatusForbidden {
		t.Fatalf("worker update = %d", code)
	}
}

func mustUsers(t *testing.T, as *AuthStore) []*User {
	t.Helper()
	users := as.ListUsers()
	if users == nil {
		t.Fatal("no users")
	}
	return users
}

func roleUserNoToken(t *testing.T, as *AuthStore, role string) (*User, string) {
	t.Helper()
	login := role + randHex(3)
	u, err := as.CreateUser(login, "senha123", role, "", "")
	if err != nil {
		t.Fatal(err)
	}
	_, token, ok := as.Authenticate(login, "senha123")
	if !ok {
		t.Fatal("cannot authenticate")
	}
	return u, token
}
