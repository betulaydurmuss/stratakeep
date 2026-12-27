package stratakeep

import (
	"sync/atomic"
	"time"

	"github.com/betulaydurmuss/stratakeep/internal/cache"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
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

// Events returns those that came after the one with this number, the oldest
// first. Only the last 200 are kept.
func (db *DB) Events(after uint64) []Event {
	db.mu.Lock()
	defer db.mu.Unlock()
	list := []Event{}
	for _, e := range db.events {
		if e.ID > after {
			list = append(list, e)
		}
	}
	return list
}

// Table is one of the files of the store.
type Table = levels.File

// Level is a row of the tree.
type Level struct {
	Level int   `json:"level"`
	Bytes int64 `json:"bytes"`
	// Limit is the size that the level may have, or 0 if only the number of
	// its runs counts.
	Limit int64 `json:"limit"`
	// Score says how much the level needs a merge. From 1 on it gets one.
	Score float64 `json:"score"`
	// Runs are the runs with their tables, the newest first.
	Runs []*levels.Run `json:"runs"`
}

// Stats describe the store. The counters start with Open.
type Stats struct {
	Strategy string `json:"strategy"`
	Seq      uint64 `json:"seq"`
	// Memory is the size of what is in no table yet, of which Waiting is
	// full and about to become one.
	Memory        int64   `json:"memory"`
	MemoryEntries int     `json:"memory_entries"`
	MemoryLimit   int64   `json:"memory_limit"`
	Waiting       int     `json:"waiting"`
	Levels        []Level `json:"levels"`
	Snapshots     int     `json:"snapshots"`
	Failed        string  `json:"failed,omitempty"`

	Gets   uint64 `json:"gets"`
	Writes uint64 `json:"writes"`
	Syncs  uint64 `json:"syncs"`
	// Asked is how often a table was asked for a key. Filtered of these were
	// answered by a filter, and Missed found nothing though the filter had
	// said that it could be there.
	Asked    uint64 `json:"asked"`
	Filtered uint64 `json:"filtered"`
	Missed   uint64 `json:"missed"`

	UserBytes  int64         `json:"user_bytes"`
	LogBytes   int64         `json:"log_bytes"`
	FlushBytes int64         `json:"flush_bytes"`
	MergeIn    int64         `json:"merge_in"`
	MergeOut   int64         `json:"merge_out"`
	Stalled    time.Duration `json:"stalled_ns"`
	Cache      cache.Stats   `json:"cache"`
}

// Tables is the number of tables.
func (s *Stats) Tables() int {
	n := 0
	for _, l := range s.Levels {
		for _, r := range l.Runs {
			n += len(r.Files)
		}
	}
	return n
}

// Bytes is the size of all tables.
func (s *Stats) Bytes() int64 {
	var n int64
	for _, l := range s.Levels {
		n += l.Bytes
	}
	return n
}

// WriteAmplification is how many bytes went to the disk for one that was
// written to the store.
func (s *Stats) WriteAmplification() float64 {
	if s.UserBytes == 0 {
		return 0
	}
	return float64(s.LogBytes+s.FlushBytes+s.MergeOut) / float64(s.UserBytes)
}

// Stats counts what is there and what was done.
func (db *DB) Stats() Stats {
	c := &db.count
	s := Stats{
		Strategy: db.opt.Strategy, MemoryLimit: db.opt.MemtableBytes,
		Gets: c.gets.Load(), Writes: c.writes.Load(), Syncs: c.syncs.Load(),
		Asked: c.asked.Load(), Filtered: c.filtered.Load(), Missed: c.missed.Load(),
		UserBytes: c.user.Load(), LogBytes: c.logged.Load(), FlushBytes: c.flushed.Load(),
		MergeIn: c.mergedIn.Load(), MergeOut: c.mergedOut.Load(), Stalled: time.Duration(c.stalled.Load()),
		Cache: db.cache.Stats(),
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	s.Seq, s.Waiting, s.Snapshots = db.seq.Load(), len(db.waiting), len(db.snapshots)
	if db.failed != nil {
		s.Failed = db.failed.Error()
	}
	for _, l := range db.state.lists {
		s.Memory += l.Size()
		s.MemoryEntries += l.Len()
	}
	cfg := db.opt.levels()
	for i, runs := range db.state.version.Levels {
		l := Level{Level: i, Bytes: db.state.version.Size(i), Score: cfg.Score(db.state.version, i), Runs: runs}
		if i > 0 && i < levels.Count-1 && cfg.Strategy == Leveled {
			l.Limit = cfg.Limit(i)
		}
		s.Levels = append(s.Levels, l)
	}
	return s
}
