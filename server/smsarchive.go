package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const smsArchiveMax = 2000

const smsKeySize = 32

// smsKeyPath is a variable so tests can repoint the key file. The key is
// generated once per server installation and never leaves the data directory.
var smsKeyPath = filepath.Join("data", "sms.key")

// smsKeyMu serializes key creation and reads: concurrent archives must share a
// single key, otherwise a racing writer would make an existing archive
// unreadable.
var smsKeyMu sync.Mutex

var errSmsKeySize = errors.New("sms.key com tamanho inválido")

// SmsRecord is one SMS entry in the server archive.
type SmsRecord struct {
	At      string `json:"at"`              // message origin time, RFC3339
	RxAt    string `json:"rx_at,omitempty"` // server receive time, RFC3339
	Event   string `json:"event"`           // "sms_in" | "sms_relayed" | "sms_device"
	From    string `json:"from,omitempty"`
	Text    string `json:"text,omitempty"`
	Via     string `json:"via,omitempty"`    // for sms_relayed: name of the relay device
	MsgID   string `json:"msg_id,omitempty"` // _id from ContentResolver (sms_device only)
	Deleted bool   `json:"deleted,omitempty"`
}

// smsEnvelope is the on-disk encrypted form. AAD is the uid, so a ciphertext
// copied to another device file does not authenticate.
type smsEnvelope struct {
	V  int    `json:"v"`
	N  string `json:"n"`
	CT string `json:"ct"`
}

// SmsArchive stores SMS on disk in data/sms_<uid>.json, encrypted with
// AES-256-GCM. Operations are concurrency-safe; each uid has its own mutex.
type SmsArchive struct {
	mus sync.Map // uid -> *sync.Mutex
}

func NewSmsArchive() *SmsArchive { return &SmsArchive{} }

// DeleteDevice removes the SMS archive for the given uid.
func (a *SmsArchive) DeleteDevice(uid string) {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	_ = os.Remove(smsFile(uid))
}

func (a *SmsArchive) mu(uid string) *sync.Mutex {
	v, _ := a.mus.LoadOrStore(uid, &sync.Mutex{})
	return v.(*sync.Mutex)
}

func smsFile(uid string) string {
	return filepath.Join("data", "sms_"+uid+".json")
}

// loadSmsKey returns the installation key, creating it on first use. A key
// file with the wrong length (crash/disk-full during creation, or a restore
// from another host) is moved aside and regenerated. The mutex serializes
// creation so concurrent archives share one key.
func loadSmsKey() ([]byte, error) {
	smsKeyMu.Lock()
	defer smsKeyMu.Unlock()

	key, err := readSmsKey()
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errSmsKeySize) {
		return nil, err
	}
	if errors.Is(err, errSmsKeySize) {
		quarantine := fmt.Sprintf("%s.corrupt-%d", smsKeyPath, time.Now().UnixNano())
		if rerr := os.Rename(smsKeyPath, quarantine); rerr != nil {
			return nil, fmt.Errorf("mover sms.key inválida: %w", rerr)
		}
		log.Printf("sms.key com tamanho inválido movida para %s; gerando nova", filepath.Base(quarantine))
	}
	if err := os.MkdirAll(filepath.Dir(smsKeyPath), 0700); err != nil {
		return nil, err
	}
	key = make([]byte, smsKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	// temp+Sync+rename: a crash can no longer leave a truncated key behind.
	tmp := fmt.Sprintf("%s.tmp-%d", smsKeyPath, time.Now().UnixNano())
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(key); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return nil, err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	if err := os.Rename(tmp, smsKeyPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return key, nil
}

func readSmsKey() ([]byte, error) {
	key, err := os.ReadFile(smsKeyPath)
	if err != nil {
		return nil, err
	}
	if len(key) != smsKeySize {
		return nil, errSmsKeySize
	}
	return key, nil
}

func encryptSms(key []byte, uid string, plain []byte) ([]byte, error) {
	gcm, err := smsGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, []byte(uid))
	env := smsEnvelope{
		V:  1,
		N:  base64.StdEncoding.EncodeToString(nonce),
		CT: base64.StdEncoding.EncodeToString(ct),
	}
	return json.Marshal(env)
}

func decryptSms(key []byte, uid string, data []byte) ([]byte, error) {
	var env smsEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	if env.V != 1 {
		return nil, fmt.Errorf("envelope SMS versão %d desconhecida", env.V)
	}
	nonce, err := base64.StdEncoding.DecodeString(env.N)
	if err != nil {
		return nil, err
	}
	ct, err := base64.StdEncoding.DecodeString(env.CT)
	if err != nil {
		return nil, err
	}
	gcm, err := smsGCM(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("nonce SMS inválido")
	}
	return gcm.Open(nil, nonce, ct, []byte(uid))
}

func smsGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (a *SmsArchive) load(uid string) []SmsRecord {
	data, err := os.ReadFile(smsFile(uid))
	if err != nil {
		return nil
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil
	}
	var recs []SmsRecord
	switch data[0] {
	case '{':
		key, err := loadSmsKey()
		if err != nil {
			return nil
		}
		plain, err := decryptSms(key, uid, data)
		if err != nil {
			a.quarantineLocked(uid, err)
			return nil
		}
		if err := json.Unmarshal(plain, &recs); err != nil {
			a.quarantineLocked(uid, err)
			return nil
		}
	case '[':
		// Legacy plaintext: appended records re-encrypt the whole file.
		if err := json.Unmarshal(data, &recs); err != nil {
			a.quarantineLocked(uid, err)
			return nil
		}
	default:
		a.quarantineLocked(uid, errors.New("formato desconhecido"))
		return nil
	}
	return recs
}

// quarantineLocked moves an unreadable archive aside so the next Append does
// not overwrite the (still valuable) ciphertext with only the new record.
// Caller holds the per-uid mutex.
func (a *SmsArchive) quarantineLocked(uid string, cause error) {
	path := smsFile(uid)
	q := fmt.Sprintf("%s.corrupt-%d", path, time.Now().UnixNano())
	if err := os.Rename(path, q); err != nil {
		log.Printf("sms: quarentena de %s falhou: %v", filepath.Base(path), err)
		return
	}
	log.Printf("sms: %s ilegível (%v); preservado como %s", filepath.Base(path), cause, filepath.Base(q))
}

func (a *SmsArchive) save(uid string, recs []SmsRecord) {
	plain, err := json.Marshal(recs)
	if err != nil {
		return
	}
	key, err := loadSmsKey()
	if err != nil {
		return
	}
	data, err := encryptSms(key, uid, plain)
	if err != nil {
		return
	}
	tmp := smsFile(uid) + ".tmp"
	if err := os.MkdirAll(filepath.Dir(tmp), 0700); err != nil {
		return
	}
	if os.WriteFile(tmp, data, 0600) != nil {
		return
	}
	_ = os.Chmod(tmp, 0600)
	_ = os.Rename(tmp, smsFile(uid))
}

// Append adds a record to the end of the archive and trims old ones past the limit.
func (a *SmsArchive) Append(uid string, rec SmsRecord) {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	recs := a.load(uid)
	recs = append(recs, rec)
	if len(recs) > smsArchiveMax {
		recs = recs[len(recs)-smsArchiveMax:]
	}
	a.save(uid, recs)
}

// Seed replaces historical SMS (event="sms_device") with a new set from the device inbox,
// keeping live records (sms_in/sms_relayed). historical must be newest-first
// (as the device returns it, DATE DESC); the archive stores oldest-first.
func (a *SmsArchive) Seed(uid string, historical []SmsRecord) {
	if len(historical) == 0 {
		return
	}
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	current := a.load(uid)
	// Keep only live records.
	var live []SmsRecord
	for _, r := range current {
		if r.Event == "sms_in" || r.Event == "sms_relayed" {
			live = append(live, r)
		}
	}
	// Reverse historical: the device sends newest→oldest, the archive stores oldest→newest.
	merged := make([]SmsRecord, 0, len(historical)+len(live))
	for i := len(historical) - 1; i >= 0; i-- {
		merged = append(merged, historical[i])
	}
	merged = append(merged, live...)
	if len(merged) > smsArchiveMax {
		merged = merged[len(merged)-smsArchiveMax:]
	}
	a.save(uid, merged)
}

// Load returns the whole archive for a device (oldest to newest).
func (a *SmsArchive) Load(uid string) []SmsRecord {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	recs := a.load(uid)
	if recs == nil {
		return []SmsRecord{}
	}
	return recs
}

// ParseDeviceSmsMessages converts messages from an sms_list payload ([]interface{})
// into []SmsRecord; order is preserved (the device sends DATE DESC).
func ParseDeviceSmsMessages(msgs []interface{}) []SmsRecord {
	recs := make([]SmsRecord, 0, len(msgs))
	for _, m := range msgs {
		mm, ok := m.(map[string]interface{})
		if !ok {
			continue
		}
		msgID, _ := mm["id"].(string)
		from, _ := mm["address"].(string)
		text, _ := mm["body"].(string)
		datems, _ := mm["date"].(float64)
		var at string
		if datems > 0 {
			at = time.UnixMilli(int64(datems)).UTC().Format(time.RFC3339)
		} else {
			at = time.Now().UTC().Format(time.RFC3339)
		}
		recs = append(recs, SmsRecord{At: at, Event: "sms_device", From: from, Text: text, MsgID: msgID})
	}
	return recs
}

// MarkDeleted marks a record as deleted from the device.
// It matches on From+Text and marks every match.
func (a *SmsArchive) MarkDeleted(uid, from, text string) {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	recs := a.load(uid)
	changed := false
	for i := range recs {
		if recs[i].From == from && recs[i].Text == text && !recs[i].Deleted {
			recs[i].Deleted = true
			changed = true
		}
	}
	if changed {
		a.save(uid, recs)
	}
}
