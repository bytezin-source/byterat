package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const smsArchiveMax = 2000

// SmsRecord is one SMS entry in the server archive.
type SmsRecord struct {
	At      string `json:"at"`    // server receive time, RFC3339
	Event   string `json:"event"` // "sms_in" | "sms_relayed" | "sms_device"
	From    string `json:"from,omitempty"`
	Text    string `json:"text,omitempty"`
	Via     string `json:"via,omitempty"`    // for sms_relayed: name of the relay device
	MsgID   string `json:"msg_id,omitempty"` // _id from ContentResolver (sms_device only)
	Deleted bool   `json:"deleted,omitempty"`
}

// SmsArchive stores SMS on disk in data/sms_<uid>.json.
// Operations are concurrency-safe; each uid has its own mutex.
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

func (a *SmsArchive) load(uid string) []SmsRecord {
	data, err := os.ReadFile(smsFile(uid))
	if err != nil {
		return nil
	}
	var recs []SmsRecord
	if json.Unmarshal(data, &recs) != nil {
		return nil
	}
	return recs
}

func (a *SmsArchive) save(uid string, recs []SmsRecord) {
	data, err := json.Marshal(recs)
	if err != nil {
		return
	}
	tmp := smsFile(uid) + ".tmp"
	if os.WriteFile(tmp, data, 0600) != nil {
		return
	}
	_ = os.Chmod(smsFile(uid), 0600)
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
