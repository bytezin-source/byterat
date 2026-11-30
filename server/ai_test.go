package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestAiCacheWinsOverRateLimit(t *testing.T) {
	h := &Hub{
		devices: map[string]*Device{"dev-1": {
			Uid:             "dev-1",
			AiAnalysis:      "analise-cacheada",
			AiLastAnalyzeAt: time.Now().Unix(),
		}},
		connUid: map[*websocket.Conn]string{},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/ai/analyze", strings.NewReader(`{"uid":"dev-1"}`))
	req = req.WithContext(context.WithValue(req.Context(), ctxUserKey{}, &User{ID: "w1", Role: RoleWorker}))
	rec := httptest.NewRecorder()

	handleAiAnalyze(h, nil, nil)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "analise-cacheada") {
		t.Fatalf("cached body missing: %s", rec.Body.String())
	}
}
