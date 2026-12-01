package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	diagQueueMax    = 4096
	diagFileMaxSize = 64 << 20
	diagRotatedMax  = 3
)

type diagLine struct {
	session string
	data    []byte
}

type diagQueue struct {
	ch chan diagLine
}

// DiagStore persists device NDJSON diagnostic sessions and pulled files.
// Each device has one ordered writer goroutine so batches never interleave.
type DiagStore struct {
	mu      sync.Mutex
	queues  map[string]*diagQueue
	lastSeq map[string]int64
	pulls   map[string]*diagPull
}

type diagPull struct {
	parts [][]byte
	got   int
	total int
}

func NewDiagStore() *DiagStore {
	return &DiagStore{
		queues:  make(map[string]*diagQueue),
		lastSeq: make(map[string]int64),
		pulls:   make(map[string]*diagPull),
	}
}

func diagDeviceDir(uid string) string {
	return filepath.Join("data", "diag", diagSafe(uid, "device"))
}

func diagSafe(name, fallback string) string {
	clean := filepath.Base(filepath.Clean(name))
	if clean == "." || clean == "" || clean == "/" {
		return fallback
	}
	return clean
}

func (d *DiagStore) queue(uid string) *diagQueue {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.queues[uid]
	if q != nil {
		return q
	}
	q = &diagQueue{ch: make(chan diagLine, diagQueueMax)}
	d.queues[uid] = q
	go d.writeLoop(uid, q.ch)
	go pruneDiagDir(diagDeviceDir(uid), 7*24*time.Hour)
	return q
}

// pruneDiagDir drops captures older than maxAge so field tests do not fill
// the disk forever.
func pruneDiagDir(dir string, maxAge time.Duration) {
	cutoff := time.Now().Add(-maxAge)
	_ = filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return nil
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			return nil
		}
		_ = os.Remove(path)
		return nil
	})
}

func (d *DiagStore) writeLoop(uid string, ch <-chan diagLine) {
	for line := range ch {
		dir := diagDeviceDir(uid)
		if err := os.MkdirAll(dir, 0700); err != nil {
			continue
		}
		path := filepath.Join(dir, diagSafe(line.session, "session")+".ndjson")
		rotateDiagFile(path)
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			continue
		}
		_, _ = f.Write(append(line.data, '\n'))
		_ = f.Close()
	}
}

func rotateDiagFile(path string) {
	st, err := os.Stat(path)
	if err != nil || st.Size() < diagFileMaxSize {
		return
	}
	_ = os.Remove(path + "." + itoa(diagRotatedMax))
	for i := diagRotatedMax - 1; i >= 1; i-- {
		_ = os.Rename(path+"."+itoa(i), path+"."+itoa(i+1))
	}
	_ = os.Rename(path, path+".1")
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

// Append stores a batch of device lines, dropping already-seen sequence
// numbers (stream retries after a reconnect) and enforcing a per-device cap.
func (d *DiagStore) Append(uid, session string, lines [][]byte) {
	if len(lines) == 0 {
		return
	}
	key := uid + "\x00" + session
	d.mu.Lock()
	last := d.lastSeq[key]
	kept := make([][]byte, 0, len(lines))
	for _, raw := range lines {
		var probe struct {
			Seq int64 `json:"seq"`
		}
		if json.Unmarshal(raw, &probe) == nil && probe.Seq > 0 {
			if probe.Seq <= last {
				continue
			}
			last = probe.Seq
		}
		kept = append(kept, raw)
	}
	if len(kept) == 0 {
		d.mu.Unlock()
		return
	}
	d.lastSeq[key] = last
	d.mu.Unlock()

	q := d.queue(uid)
	for _, raw := range kept {
		select {
		case q.ch <- diagLine{session: session, data: raw}:
		default:
			// Queue full: drop the oldest slot by draining once.
			select {
			case <-q.ch:
			default:
			}
			select {
			case q.ch <- diagLine{session: session, data: raw}:
			default:
			}
		}
	}
}

// SaveChunk reassembles a chunked file sent by `diag_pull` / `diag_shot`.
func (d *DiagStore) SaveChunk(uid, name string, part, parts int, data []byte) (string, bool) {
	if parts <= 0 || part < 0 || part >= parts {
		return "", false
	}
	key := uid + "\x00" + name
	d.mu.Lock()
	p := d.pulls[key]
	if p == nil || p.total != parts {
		p = &diagPull{parts: make([][]byte, parts), total: parts}
		d.pulls[key] = p
	}
	if p.parts[part] == nil {
		p.parts[part] = data
		p.got++
	}
	complete := p.got == p.total
	var joined []byte
	if complete {
		for _, chunk := range p.parts {
			joined = append(joined, chunk...)
		}
		delete(d.pulls, key)
	}
	d.mu.Unlock()
	if !complete {
		return "", false
	}
	dir := diagDeviceDir(uid)
	if strings.Contains(name, "/") {
		dir = filepath.Join(dir, diagSafe(filepath.Dir(name), "files"))
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", false
	}
	path := filepath.Join(dir, diagSafe(name, "file"))
	root := diagDeviceDir(uid)
	if !strings.HasPrefix(path, root+string(os.PathSeparator)) {
		path = filepath.Join(root, diagSafe(name, "file"))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", false
	}
	if err := os.WriteFile(path, joined, 0600); err != nil {
		return "", false
	}
	return path, true
}

func (d *DiagStore) DeleteDevice(uid string) {
	_ = os.RemoveAll(diagDeviceDir(uid))
}

// RouteLog writes one JSON line per authenticated API request.
// Disabled unless config `diag_log` is on.
type RouteLog struct {
	mu  sync.Mutex
	day string
	f   *os.File
}

func NewRouteLog() *RouteLog { return &RouteLog{} }

func (l *RouteLog) Append(v map[string]any) {
	day := time.Now().Format("20060102")
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil || l.day != day {
		if l.f != nil {
			_ = l.f.Close()
			l.f = nil
		}
		if err := os.MkdirAll(filepath.Join("data", "diag"), 0700); err != nil {
			return
		}
		f, err := os.OpenFile(filepath.Join("data", "diag", "server-"+day+".jsonl"),
			os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return
		}
		l.f, l.day = f, day
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = l.f.Write(append(raw, '\n'))
}

// diagRouteLogger records API routes while `diag_log` is enabled.
func diagRouteLogger(next http.Handler, cfg *ConfigStore, rl *RouteLog, auth *AuthStore) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg == nil || !cfg.Get().DiagLog ||
			(r.URL.Path != "/ws" && !strings.HasPrefix(r.URL.Path, "/api/")) {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		entry := map[string]any{
			"t":      time.Now().UTC().Format(time.RFC3339Nano),
			"route":  r.URL.Path,
			"meth":   r.Method,
			"status": sw.status,
			"ms":     time.Since(start).Milliseconds(),
			"ip":     extractClientIP(r),
		}
		if u := auth.resolveUser(r); u != nil {
			entry["user"] = u.Login
			entry["role"] = u.Role
		}
		if q := r.URL.RawQuery; q != "" && len(q) <= 300 {
			entry["query"] = diagSanitizeQuery(q)
		}
		rl.Append(entry)
	})
}

// diagSanitizeQuery drops secrets that the panel passes in the query string.
func diagSanitizeQuery(raw string) string {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return raw
	}
	for _, key := range []string{"token", "session", "key", "password", "cookie"} {
		if _, ok := values[key]; ok {
			values.Set(key, "***")
		}
	}
	return values.Encode()
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	return w.ResponseWriter.Write(p)
}

// Unwrap keeps http.Flusher/Hijacker working (WebSocket uses Hijacker).
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response does not support hijacking")
	}
	return h.Hijack()
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
