package stratakeep

import (
	"sync/atomic"
	"time"
)

type counters struct {
	gets, writes, syncs                   atomic.Uint64
	asked, filtered, missed               atomic.Uint64
	user, logged                          atomic.Int64
	flushed, mergedIn, mergedOut, stalled atomic.Int64
}

// Event is something that happened to the tables.
type Event struct {
	ID uint64    `json:"id"`
	At time.Time `json:"at"`
	// Kind is flush, merge, or move for a table that sank as it was.
	Kind   string   `json:"kind"`
	Reason string   `json:"reason"`
	From   []int    `json:"from"`
	To     int      `json:"to"`
	In     []uint64 `json:"in"`
	Out    []uint64 `json:"out"`
	// BytesIn were read and BytesOut written. Dropped is the number of
	// entries that nobody needed any more.
	BytesIn  int64         `json:"bytes_in"`
	BytesOut int64         `json:"bytes_out"`
	Entries  uint64        `json:"entries"`
	Dropped  uint64        `json:"dropped"`
	Took     time.Duration `json:"took_ns"`
}

const maxEvents = 200

// note keeps an event. The caller holds mu.
func (db *DB) note(e Event) {
	db.eventID++
	e.ID, e.At = db.eventID, time.Now()
	if len(db.events) == maxEvents {
		db.events = append(db.events[:0], db.events[1:]...)
	}
	db.events = append(db.events, e)
	db.opt.Log.Debug(e.Kind, "reason", e.Reason, "to", e.To, "in", len(e.In), "out", len(e.Out), "bytes", e.BytesOut, "took", e.Took)
}
