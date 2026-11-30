package main

import (
	"time"

	"github.com/gorilla/websocket"
)

// writeBinaryLocked writes a binary WS frame; called only under h.mu.
func writeBinaryLocked(conn *websocket.Conn, data []byte) bool {
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteMessage(websocket.BinaryMessage, data); err != nil {
		_ = conn.Close()
		return false
	}
	return true
}

// frameToWatchersLocked queues a screen/mic frame for every subscribed UI
// connection; under h.mu. The writer goroutine does the network I/O.
func (h *Hub) frameToWatchersLocked(uid string, data []byte) {
	for _, cli := range h.ui {
		if cli.watched[uid] && h.eventVisibleLocked(cli.user, uid) {
			cli.pushFrame(data)
		}
	}
}

// eventToWatchersLocked sends an event (screen_state, mic_state) only to
// watchers of uid; under h.mu.
func (h *Hub) eventToWatchersLocked(uid string, payload map[string]any) {
	for _, cli := range h.ui {
		if cli.watched[uid] && h.eventVisibleLocked(cli.user, uid) {
			cli.pushMsg(payload)
		}
	}
}

// screenEventToWatchersLocked sends screen_state only to watchers of uid;
// under h.mu.
func (h *Hub) screenEventToWatchersLocked(uid string, payload map[string]any) {
	h.eventToWatchersLocked(uid, payload)
}

// screenOfflineLocked runs when a device disconnects: it clears subscriptions
// to its screen and sends watchers offline screen_state/mic_state; under h.mu.
func (h *Hub) screenOfflineLocked(uid string) {
	screenMsg := map[string]any{
		"type":   "event",
		"event":  "screen_state",
		"active": false,
		"error":  "offline",
		"id":     uid,
		"uid":    uid,
	}
	micMsg := map[string]any{
		"type":   "event",
		"event":  "mic_state",
		"active": false,
		"error":  "offline",
		"id":     uid,
		"uid":    uid,
	}
	for _, cli := range h.ui {
		if !cli.watched[uid] {
			continue
		}
		delete(cli.watched, uid)
		cli.pushMsg(screenMsg)
		cli.pushMsg(micMsg)
	}
}
