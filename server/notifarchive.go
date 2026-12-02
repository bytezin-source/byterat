package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

const (
	notifArchiveMax = 500
	notifSeedMax    = 200
)

// NotifRecord is one notification entry in the archive.
type NotifRecord struct {
	At    string `json:"at"`
	RxAt  string `json:"rx_at,omitempty"`
	Pkg   string `json:"pkg,omitempty"`
	App   string `json:"app,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text,omitempty"`
}

// NotifArchive stores notifications on disk in data/notif_<uid>.json.
type NotifArchive struct {
	mus sync.Map // uid -> *sync.Mutex
}

func NewNotifArchive() *NotifArchive { return &NotifArchive{} }

func (a *NotifArchive) DeleteDevice(uid string) {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	_ = os.Remove(notifFile(uid))
}

func (a *NotifArchive) mu(uid string) *sync.Mutex {
	v, _ := a.mus.LoadOrStore(uid, &sync.Mutex{})
	return v.(*sync.Mutex)
}

func notifFile(uid string) string {
	return filepath.Join("data", "notif_"+uid+".json")
}

func (a *NotifArchive) load(uid string) []NotifRecord {
	data, err := os.ReadFile(notifFile(uid))
	if err != nil {
		return nil
	}
	var recs []NotifRecord
	if json.Unmarshal(data, &recs) != nil {
		return nil
	}
	return recs
}

func (a *NotifArchive) save(uid string, recs []NotifRecord) {
	data, err := json.Marshal(recs)
	if err != nil {
		return
	}
	tmp := notifFile(uid) + ".tmp"
	if os.WriteFile(tmp, data, 0600) != nil {
		return
	}
	_ = os.Chmod(notifFile(uid), 0600)
	_ = os.Rename(tmp, notifFile(uid))
}

// AppendSeed adds a curtain-read record unless the same notification (same
// post time, package, title and text) is already stored. Repeated reads must
// not consume the archive slots with duplicates.
func (a *NotifArchive) AppendSeed(uid string, rec NotifRecord) {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	recs := a.load(uid)
	for i := len(recs) - 1; i >= 0; i-- {
		r := recs[i]
		if r.At == rec.At && r.Pkg == rec.Pkg && r.Title == rec.Title && r.Text == rec.Text {
			return
		}
	}
	recs = append(recs, rec)
	if len(recs) > notifArchiveMax {
		recs = recs[len(recs)-notifArchiveMax:]
	}
	a.save(uid, recs)
}

// Append adds a record and trims old ones past the limit.
func (a *NotifArchive) Append(uid string, rec NotifRecord) {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	recs := a.load(uid)
	recs = append(recs, rec)
	if len(recs) > notifArchiveMax {
		recs = recs[len(recs)-notifArchiveMax:]
	}
	a.save(uid, recs)
}

// Load returns the whole archive (oldest to newest).
func (a *NotifArchive) Load(uid string) []NotifRecord {
	mu := a.mu(uid)
	mu.Lock()
	defer mu.Unlock()
	recs := a.load(uid)
	if recs == nil {
		return []NotifRecord{}
	}
	return recs
}
