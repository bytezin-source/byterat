package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDeviceMetaWorkerNickAssignment(t *testing.T) {
	deps, mux := roleTestDeps(t)
	deps.hub.devices["uid-1"] = &Device{Uid: "uid-1", Name: "device-1"}

	_, adminToken := roleUser(t, deps.auth, RoleAdmin)
	worker1, err := deps.auth.CreateUser("wk-1", "senha123", RoleWorker, "op-1", "")
	if err != nil {
		t.Fatal(err)
	}
	worker2, err := deps.auth.CreateUser("wk-2", "senha123", RoleWorker, "op-2", "")
	if err != nil {
		t.Fatal(err)
	}

	if code := doRole(t, mux, adminToken, http.MethodPatch, "/api/devices/uid-1/meta", `{"worker_nick":"op-1"}`); code != http.StatusOK {
		t.Fatalf("PATCH worker_nick = %d", code)
	}

	deps.hub.mu.Lock()
	vis1 := len(deps.hub.snapshotForUserLocked(worker1).List)
	vis2 := len(deps.hub.snapshotForUserLocked(worker2).List)
	deps.hub.mu.Unlock()
	if vis1 != 1 || vis2 != 0 {
		t.Fatalf("worker visibility = %d/%d, quero 1/0", vis1, vis2)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/devices/uid-1/meta", nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: adminToken})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"worker_nick":"op-1"`) {
		t.Fatalf("GET meta = %d %s", rec.Code, rec.Body.String())
	}

	if code := doRole(t, mux, adminToken, http.MethodPatch, "/api/devices/uid-1/meta", `{"worker_nick":""}`); code != http.StatusOK {
		t.Fatalf("PATCH clear = %d", code)
	}
	deps.hub.mu.Lock()
	vis1 = len(deps.hub.snapshotForUserLocked(worker1).List)
	deps.hub.mu.Unlock()
	if vis1 != 0 {
		t.Fatalf("worker ainda vê %d dispositivo(s) após limpar", vis1)
	}
}
