package main

import (
	"net/http"
	"sort"
	"sync"
	"time"
)

const debugRingCap = 500

type DbgKind string

const (
	DbgConnect    DbgKind = "connect"
	DbgDisconnect DbgKind = "disconnect"
	DbgPingSent   DbgKind = "ping"
	DbgPongRecv   DbgKind = "pong"
	DbgLogcat     DbgKind = "logcat"
	DbgProcess    DbgKind = "process"
	DbgTelemetry  DbgKind = "telemetry"
	DbgExitLog    DbgKind = "exit_log"
	DbgDiagBatch  DbgKind = "diag_batch"
	DbgNotifRead  DbgKind = "notif_read"
)

type DebugEvent struct {
	T       time.Time   `json:"t"`
	Kind    DbgKind     `json:"kind"`
	Payload interface{} `json:"payload,omitempty"`
}

type devDbg struct {
	events      [debugRingCap]DebugEvent
	head        int   // next write index
	count       int   // filled (≤ debugRingCap)
	PingMs      int64 // last RTT; -1 = unknown
	pingSentAt  time.Time
	missedPings int // pings without a pong since last pong
	name        string
}

func (dd *devDbg) add(kind DbgKind, payload interface{}) {
	dd.events[dd.head] = DebugEvent{T: time.Now(), Kind: kind, Payload: payload}
	dd.head = (dd.head + 1) % debugRingCap
	if dd.count < debugRingCap {
		dd.count++
	}
}

// snapshot returns events newest-first (up to limit; 0 = all).
func (dd *devDbg) snapshot(limit int) []DebugEvent {
	n := dd.count
	if n == 0 {
		return nil
	}
	raw := make([]DebugEvent, n)
	if n < debugRingCap {
		copy(raw, dd.events[:n])
	} else {
		k := copy(raw, dd.events[dd.head:])
		copy(raw[k:], dd.events[:dd.head])
	}
	// reverse → newest first
	for i, j := 0, len(raw)-1; i < j; i, j = i+1, j-1 {
		raw[i], raw[j] = raw[j], raw[i]
	}
	if limit > 0 && limit < len(raw) {
		return raw[:limit]
	}
	return raw
}

// DebugStore is a concurrency-safe debug event store.
type DebugStore struct {
	mu  sync.Mutex
	dev map[string]*devDbg // uid → state
}

func NewDebugStore() *DebugStore {
	return &DebugStore{dev: make(map[string]*devDbg)}
}

func (ds *DebugStore) get(uid string) *devDbg {
	d, ok := ds.dev[uid]
	if !ok {
		d = &devDbg{PingMs: -1}
		ds.dev[uid] = d
	}
	return d
}

// Add records an arbitrary event.
func (ds *DebugStore) Add(uid string, kind DbgKind, payload interface{}) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	ds.get(uid).add(kind, payload)
}

// SetName caches the device name (so Summary does not hold hub.mu).
func (ds *DebugStore) SetName(uid, name string) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	ds.get(uid).name = name
}

// PingSent records when an application-level ping was sent.
// When the previous ping got no pong, it increments missedPings.
func (ds *DebugStore) PingSent(uid string) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	d := ds.get(uid)
	if !d.pingSentAt.IsZero() {
		d.missedPings++
	}
	d.pingSentAt = time.Now()
	d.add(DbgPingSent, nil)
}

// PongReceived computes RTT and resets missedPings.
func (ds *DebugStore) PongReceived(uid string) int64 {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	d := ds.get(uid)
	if d.pingSentAt.IsZero() {
		return -1
	}
	ms := time.Since(d.pingSentAt).Milliseconds()
	d.PingMs = ms
	d.pingSentAt = time.Time{}
	d.missedPings = 0
	d.add(DbgPongRecv, map[string]int64{"ms": ms})
	return ms
}

// MissedPings returns the current missed pong count for uid.
func (ds *DebugStore) MissedPings(uid string) int {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	d, ok := ds.dev[uid]
	if !ok {
		return 0
	}
	return d.missedPings
}

// ResetMissedPings clears the counter on connect (new session).
func (ds *DebugStore) ResetMissedPings(uid string) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	ds.get(uid).missedPings = 0
	ds.get(uid).pingSentAt = time.Time{}
}

// ---- API ----

type dbgSummaryRow struct {
	UID    string    `json:"uid"`
	Device string    `json:"device"`
	PingMs int64     `json:"ping_ms"`
	Count  int       `json:"count"`
	Last   time.Time `json:"last,omitempty"`
}

func (ds *DebugStore) summary(hub *Hub) []dbgSummaryRow {
	// Snapshot the debug store first, then take the hub lock. Never hold both:
	// the pong handler takes hub.mu and then ds.mu (h.dbg.Add), so the reverse
	// order here used to deadlock the whole process.
	ds.mu.Lock()
	out := make([]dbgSummaryRow, 0, len(ds.dev))
	for uid, dd := range ds.dev {
		row := dbgSummaryRow{UID: uid, PingMs: dd.PingMs, Count: dd.count, Device: dd.name}
		if dd.count > 0 {
			idx := (dd.head - 1 + debugRingCap) % debugRingCap
			row.Last = dd.events[idx].T
		}
		out = append(out, row)
	}
	ds.mu.Unlock()

	hub.mu.Lock()
	for i := range out {
		if d, ok := hub.devices[out[i].UID]; ok && d.Name != "" {
			out[i].Device = d.Name
		}
	}
	hub.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out
}

type dbgDeviceResp struct {
	UID         string       `json:"uid"`
	Device      string       `json:"device"`
	PingMs      int64        `json:"ping_ms"`
	DiagDropped int64        `json:"diag_dropped"`
	DiagFailed  int64        `json:"diag_failed"`
	Events      []DebugEvent `json:"events"`
}

func (ds *DebugStore) deviceEvents(uid string) dbgDeviceResp {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	dd, ok := ds.dev[uid]
	if !ok {
		return dbgDeviceResp{UID: uid, PingMs: -1}
	}
	return dbgDeviceResp{
		UID:    uid,
		Device: dd.name,
		PingMs: dd.PingMs,
		Events: dd.snapshot(0),
	}
}

// handleDebugSummary (GET /api/debug) lists all devices with a short status.
func handleDebugSummary(auth *AuthStore, ds *DebugStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		writeJSON(w, http.StatusOK, ds.summary(hub))
	})
}

// handleDebugDevice (GET /api/debug/{uid}) returns all events for one device.
func handleDebugDevice(auth *AuthStore, ds *DebugStore, hub *Hub) http.HandlerFunc {
	return auth.RequireJSON(func(w http.ResponseWriter, r *http.Request) {
		u := userFromCtx(r)
		if u.Role != RoleOwner && u.Role != RoleAdmin {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "sem acesso"})
			return
		}
		uid := r.PathValue("uid")
		resp := ds.deviceEvents(uid)
		if hub.diagStore != nil {
			resp.DiagDropped, resp.DiagFailed = hub.diagStore.Stats(uid)
		}
		writeJSON(w, http.StatusOK, resp)
	})
}
