package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// ─── Channels and keys ────────────────────────────────────────────────────────

const (
	rcPresenceCh = "rc:presence" // device online/offline events
	rcEventCh    = "rc:event"    // device events (pin, sms, otp, …)
	rcStreamCh   = "rc:stream"   // live screen/mic frames + stream state
	rcCmdChFmt   = "rc:cmd:%s"   // commands for a specific server: rc:cmd:{serverID}
	rcDevKeyFmt  = "rc:dev:%s"   // presence TTL key: rc:dev:{uid} → serverID
	rcDevTTL     = 90 * time.Second
)

// ─── Message types ────────────────────────────────────────────────────────────

// rcPresenceMsg is a device appearance/disappearance event.
// type: "online" | "offline" | "hello" (request a dump of all online devices)
type rcPresenceMsg struct {
	Type       string `json:"type"`
	UID        string `json:"uid,omitempty"`
	ServerID   string `json:"server"`
	Name       string `json:"name,omitempty"`
	Number     string `json:"number,omitempty"`
	Battery    int    `json:"battery,omitempty"`
	Net        string `json:"net,omitempty"`
	Signal     int    `json:"signal,omitempty"`
	WorkerNick string `json:"worker_nick,omitempty"`
	A11y       bool   `json:"a11y,omitempty"`
}

// rcEventMsg is a device event for panels on every server.
type rcEventMsg struct {
	ServerID string          `json:"server"`
	UID      string          `json:"uid"`
	Payload  json.RawMessage `json:"payload"`
}

// rcStreamMsg carries one stream frame or stream state between servers.
// Kind is "screen", "mic" or "event" (for screen_state/mic_state).
type rcStreamMsg struct {
	ServerID string          `json:"server"`
	UID      string          `json:"uid"`
	Kind     string          `json:"kind"`
	Data     []byte          `json:"data,omitempty"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

// rcCmdMsg is a command from a panel on one server to a device on another.
type rcCmdMsg struct {
	UID string          `json:"uid"`
	Cmd json.RawMessage `json:"cmd"`
}

// ─── Redis client ─────────────────────────────────────────────────────────────

type redisHub struct {
	rdb      *redis.Client
	serverID string
	ctx      context.Context
	cancel   context.CancelFunc
}

// newRedisHub creates a Redis connection.
// When url is empty it returns a stub whose methods are no-ops.
func newRedisHub(url, serverID string) *redisHub {
	rh := &redisHub{serverID: serverID}
	if url == "" {
		return rh
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		log.Printf("redis: invalid URL: %v; Redis disabled", err)
		return rh
	}
	ctx, cancel := context.WithCancel(context.Background())
	rh.ctx = ctx
	rh.cancel = cancel
	rh.rdb = redis.NewClient(opt)
	if pingErr := rh.rdb.Ping(ctx).Err(); pingErr != nil {
		log.Printf("redis: ping failed: %v; Redis disabled", pingErr)
		_ = rh.rdb.Close()
		rh.rdb = nil
		cancel()
		rh.ctx = nil
		rh.cancel = nil
	} else {
		log.Printf("redis: connected, serverID=%s", serverID)
	}
	return rh
}

func (rh *redisHub) enabled() bool { return rh != nil && rh.rdb != nil }

// publish sends v to channel as JSON.
func (rh *redisHub) publish(channel string, v any) {
	if !rh.enabled() {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	if err := rh.rdb.Publish(rh.ctx, channel, data).Err(); err != nil {
		log.Printf("redis: publish %s: %v", channel, err)
	}
}

// subscribe subscribes to channels and returns *redis.PubSub.
func (rh *redisHub) subscribe(channels ...string) *redis.PubSub {
	return rh.rdb.Subscribe(rh.ctx, channels...)
}

// setDeviceOnline writes the presence TTL key.
func (rh *redisHub) setDeviceOnline(uid string) {
	if !rh.enabled() {
		return
	}
	_ = rh.rdb.Set(rh.ctx, fmt.Sprintf(rcDevKeyFmt, uid), rh.serverID, rcDevTTL).Err()
}

// renewDeviceTTL refreshes the TTL of an existing key (called from heartbeat).
func (rh *redisHub) renewDeviceTTL(uid string) {
	if !rh.enabled() {
		return
	}
	_ = rh.rdb.Expire(rh.ctx, fmt.Sprintf(rcDevKeyFmt, uid), rcDevTTL).Err()
}

// setDeviceOffline deletes the presence key.
func (rh *redisHub) setDeviceOffline(uid string) {
	if !rh.enabled() {
		return
	}
	_ = rh.rdb.Del(rh.ctx, fmt.Sprintf(rcDevKeyFmt, uid)).Err()
}

// getDeviceServer returns the device owner serverID (empty = not found).
func (rh *redisHub) getDeviceServer(uid string) string {
	if !rh.enabled() {
		return ""
	}
	val, err := rh.rdb.Get(rh.ctx, fmt.Sprintf(rcDevKeyFmt, uid)).Result()
	if err != nil {
		return ""
	}
	return val
}

// myCmdChannel is the channel for commands from other servers to this one.
func (rh *redisHub) myCmdChannel() string {
	return fmt.Sprintf(rcCmdChFmt, rh.serverID)
}

// cmdChannelFor is the command channel of the target server.
func (rh *redisHub) cmdChannelFor(serverID string) string {
	return fmt.Sprintf(rcCmdChFmt, serverID)
}

func (rh *redisHub) close() {
	if !rh.enabled() {
		return
	}
	rh.cancel()
	_ = rh.rdb.Close()
}
