package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/oauth2/google"
)

// ErrFcmUnregistered is returned by SendWake when FCM replies 404:
// the device token expired (app reinstall, Play Services update).
// Callers must remove that token from storage.
var ErrFcmUnregistered = errors.New("fcm: token unregistered")

// FcmSender sends data-only high-priority FCM through the HTTP v1 API.
// It disables itself silently when no service account key is found.
type FcmSender struct {
	projectID string
	tokenSrc  func() (string, error)
	client    *http.Client
}

// findCredentials looks for a service account key: first service_account.json
// next to the server, then any *-firebase-adminsdk-*.json (server/ or app/).
func findCredentials(credPath string) []byte {
	candidates := []string{credPath}
	for _, dir := range []string{".", "../app", ".."} {
		if matches, err := filepath.Glob(filepath.Join(dir, "*-firebase-adminsdk-*.json")); err == nil {
			candidates = append(candidates, matches...)
		}
	}
	for _, path := range candidates {
		if data, err := os.ReadFile(path); err == nil {
			log.Printf("fcm: service account key: %s", path)
			return data
		}
	}
	return nil
}

func NewFcmSender(credPath string) *FcmSender {
	data := findCredentials(credPath)
	if data == nil {
		log.Printf("fcm: key not found (%s or *-firebase-adminsdk-*.json); FCM disabled", credPath)
		return nil
	}
	cfg, err := google.JWTConfigFromJSON(data, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		log.Printf("fcm: bad service account key: %v; FCM disabled", err)
		return nil
	}
	var meta struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(data, &meta); err != nil || meta.ProjectID == "" {
		log.Printf("fcm: no project_id in key; FCM disabled")
		return nil
	}
	ts := cfg.TokenSource(context.Background())
	log.Printf("fcm: enabled, project %s", meta.ProjectID)
	return &FcmSender{
		projectID: meta.ProjectID,
		tokenSrc: func() (string, error) {
			t, err := ts.Token()
			if err != nil {
				return "", err
			}
			return t.AccessToken, nil
		},
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

// SendWake wakes the device with a data-only high-priority message.
func (f *FcmSender) SendWake(token string) error {
	if f == nil || token == "" {
		return nil
	}
	accessToken, err := f.tokenSrc()
	if err != nil {
		return fmt.Errorf("oauth token: %w", err)
	}
	body, _ := json.Marshal(map[string]any{
		"message": map[string]any{
			"token": token,
			"data":  map[string]string{"reason": "wake"},
			"android": map[string]any{
				"priority": "HIGH",
			},
		},
	})
	url := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", f.projectID)
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	// Read the body for diagnostics (capped at 1 KB).
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
	if resp.StatusCode == http.StatusNotFound {
		// FCM UNREGISTERED: the token no longer exists.
		return ErrFcmUnregistered
	}
	return fmt.Errorf("fcm status %d: %s", resp.StatusCode, strings.TrimSpace(string(bodyBytes)))
}
