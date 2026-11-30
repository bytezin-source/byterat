package main

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

// TwWallet is a TrustWallet wallet for one device.
type TwWallet struct {
	DeviceID    string  `json:"device_id"`
	SolAddress  string  `json:"sol_address"`
	UsdtAddress string  `json:"usdt_address"`
	Sol         float64 `json:"sol"`
	Usd         float64 `json:"usd"` // SOL * rate
	Usdt        float64 `json:"usdt"`
	UpdatedAt   int64   `json:"updated_at"`
}

// TwTx is one transaction history entry.
type TwTx struct {
	ID        int64   `json:"id"`
	DeviceID  string  `json:"device_id"`
	Token     string  `json:"token"` // "sol" | "usdt"
	Delta     float64 `json:"delta"`
	Reason    string  `json:"reason"`
	CreatedAt int64   `json:"created_at"`
}

// solToUsd is an approximate SOL/USD rate; update manually when needed.
const solToUsd = 165.43

// twWalletMax caps the public register map; the oldest wallet is evicted when
// it is full so an unauthenticated script cannot grow it forever.
var twWalletMax = 20000

type TwStore struct {
	mu       sync.Mutex
	wallets  map[string]*TwWallet
	txs      []TwTx
	nextTxID int64
	path     string
}

type twDisk struct {
	Wallets map[string]*TwWallet `json:"wallets"`
	Txs     []TwTx               `json:"txs"`
	NextTx  int64                `json:"next_tx"`
}

func NewTwStore(path string) *TwStore {
	s := &TwStore{
		wallets:  make(map[string]*TwWallet),
		path:     path,
		nextTxID: 1,
	}
	s.load()
	return s
}

func (s *TwStore) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var d twDisk
	if json.Unmarshal(data, &d) == nil {
		if d.Wallets != nil {
			s.wallets = d.Wallets
		}
		if d.Txs != nil {
			s.txs = d.Txs
		}
		if d.NextTx > 0 {
			s.nextTxID = d.NextTx
		}
	}
}

func (s *TwStore) saveLocked() {
	d := twDisk{Wallets: s.wallets, Txs: s.txs, NextTx: s.nextTxID}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Chmod(s.path, 0600)
		_ = os.Rename(tmp, s.path)
	}
}

// Register lets a device register wallet addresses on first open.
// The SOL address always updates; the USDT address is set only when empty (manual values win).
func (s *TwStore) Register(deviceID, solAddress, usdtAddress string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.wallets[deviceID]
	if w == nil {
		w = s.newWalletLocked(deviceID)
	}
	if solAddress != "" {
		w.SolAddress = solAddress
	}
	if w.UsdtAddress == "" {
		w.UsdtAddress = usdtAddress
	}
	w.UpdatedAt = time.Now().Unix()
	s.saveLocked()
}

// newWalletLocked inserts a wallet, evicting the oldest one at the cap.
// Caller holds s.mu.
func (s *TwStore) newWalletLocked(deviceID string) *TwWallet {
	if len(s.wallets) >= twWalletMax {
		var oldestID string
		oldest := time.Now().Unix() + 1
		for id, w := range s.wallets {
			if w.UpdatedAt < oldest {
				oldest = w.UpdatedAt
				oldestID = id
			}
		}
		if oldestID != "" {
			delete(s.wallets, oldestID)
		}
	}
	w := &TwWallet{DeviceID: deviceID}
	s.wallets[deviceID] = w
	return w
}

// GetBalance returns the wallet or an empty stub.
func (s *TwStore) GetBalance(deviceID string) TwWallet {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.wallets[deviceID]; w != nil {
		return *w
	}
	return TwWallet{DeviceID: deviceID}
}

// Credit applies delta to balances (positive=add, clamped to ≥ 0).
func (s *TwStore) Credit(deviceID string, solDelta, usdtDelta float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.wallets[deviceID]
	if w == nil {
		w = s.newWalletLocked(deviceID)
	}
	w.Sol = twMax0(w.Sol + solDelta)
	w.Usd = w.Sol * solToUsd
	w.Usdt = twMax0(w.Usdt + usdtDelta)
	w.UpdatedAt = time.Now().Unix()
	s.saveLocked()
}

// Withdraw zeroes a balance: "sol" | "usdt" | "all".
func (s *TwStore) Withdraw(deviceID, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.wallets[deviceID]
	if w == nil {
		return
	}
	switch token {
	case "sol":
		w.Sol, w.Usd = 0, 0
	case "usdt":
		w.Usdt = 0
	default:
		w.Sol, w.Usd, w.Usdt = 0, 0, 0
	}
	w.UpdatedAt = time.Now().Unix()
	s.saveLocked()
}

// SetAddress sets SOL and/or USDT addresses (empty string = unchanged).
func (s *TwStore) SetAddress(deviceID, solAddress, usdtAddress string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.wallets[deviceID]
	if w == nil {
		w = s.newWalletLocked(deviceID)
	}
	if solAddress != "" {
		w.SolAddress = solAddress
	}
	if usdtAddress != "" {
		w.UsdtAddress = usdtAddress
	}
	w.UpdatedAt = time.Now().Unix()
	s.saveLocked()
}

// AddTx appends a history entry.
func (s *TwStore) AddTx(deviceID, token string, delta float64, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.txs = append(s.txs, TwTx{
		ID:        s.nextTxID,
		DeviceID:  deviceID,
		Token:     token,
		Delta:     delta,
		Reason:    reason,
		CreatedAt: time.Now().Unix(),
	})
	s.nextTxID++
	// Trim to 5000 entries across all devices.
	if len(s.txs) > 5000 {
		s.txs = s.txs[len(s.txs)-5000:]
	}
	s.saveLocked()
}

// TxHistory returns up to 50 recent transactions for a device (newest first).
func (s *TwStore) TxHistory(deviceID string) []TwTx {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []TwTx
	for i := len(s.txs) - 1; i >= 0 && len(out) < 50; i-- {
		if s.txs[i].DeviceID == deviceID {
			out = append(out, s.txs[i])
		}
	}
	return out
}

// ListWallets returns all wallets sorted by least recent update.
func (s *TwStore) ListWallets() []TwWallet {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TwWallet, 0, len(s.wallets))
	for _, w := range s.wallets {
		out = append(out, *w)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	return out
}

func twMax0(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}
