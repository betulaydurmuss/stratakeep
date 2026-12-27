// Package stratakeep is a key-value store that lives inside a program. Keys
// and values are bytes, and keys are kept in order.
//
// Writes go to a log and into memory. What is in memory becomes a sorted
// table on the disk from time to time, and tables are merged into larger
// ones in the background: a log-structured merge tree.
//
//	db, err := stratakeep.Open("data", nil)
//	...
//	err = db.Put([]byte("colour"), []byte("ochre"))
//	value, err := db.Get([]byte("colour"))
//
// A store may be used by any number of goroutines, but only by one process.
package stratakeep

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/betulaydurmuss/stratakeep/internal/bloom"
	"github.com/betulaydurmuss/stratakeep/internal/cache"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/skip"
	"github.com/betulaydurmuss/stratakeep/internal/table"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Errors that callers may want to tell apart.
var (
	ErrNotFound = errors.New("key not found")
	ErrClosed   = errors.New("the store is closed")
	ErrReadOnly = errors.New("the store is open for reading only")
	ErrTooLarge = errors.New("key or value too large")
	ErrLocked   = vfs.ErrLocked
	// ErrNoStore is returned by Open with MustExist.
	ErrNoStore = manifest.ErrNone
	// ErrCorrupt is wrapped by errors about files that were damaged.
	ErrCorrupt = errors.New("the store is damaged")
)

// DB is an open store.
type DB struct {
	opt   Options
	fs    vfs.FS
	dir   string
	lock  io.Closer
	cache *cache.Cache

	// turn is held by the one goroutine that writes.
	turn  sync.Mutex
	queue struct {
		sync.Mutex
		list []*request
	}

	// seq is the number of the last write that can be seen.
	seq atomic.Uint64

	mu   sync.Mutex
	cond *sync.Cond // whenever something below changes
	mem  *memtable
	// waiting are full memtables that are not in a table yet, oldest first.
	waiting   []*memtable
	state     *state
	tables    map[uint64]*handle
	man       *manifest.Log
	log       uint64 // as in the manifest
	next      uint64
	cursors   [levels.Count][]byte
	snapshots map[*Snapshot]struct{}
	failed    error
	closed    bool
	events    []Event
	eventID   uint64

	stop    atomic.Bool
	merging sync.Mutex // held while tables are merged
	done    sync.WaitGroup
	count   counters
	found   Recovery
}

// memtable is a list in memory with the log that has the same entries.
type memtable struct {
	list *skip.List
	log  uint64
	file vfs.File
}

// state is all that a reader has to look at. It never changes; readers hold
// on to it so that no table is removed under them.
type state struct {
	// lists are those of the memtables, the newest first.
	lists   []*skip.List
	version *levels.Version
	refs    int
}

// handle is a table that is part of at least one state.
type handle struct {
	refs int
	mu   sync.Mutex
	r    *table.Reader
	gone bool
}

func (db *DB) path(name string) string { return filepath.Join(db.dir, name) }

// table returns the reader of a table that is part of a state in use.
func (db *DB) table(num uint64) (*table.Reader, error) {
	db.mu.Lock()
	h := db.tables[num]
	db.mu.Unlock()
	if h == nil {
		return nil, ErrClosed
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.gone {
		return nil, ErrClosed
	}
	if h.r == nil {
		f, err := db.fs.Open(db.path(manifest.TableName(num)))
		if err != nil {
			return nil, err
		}
		if h.r, err = table.Open(f, num, db.cache); err != nil {
			h.r = nil
			return nil, damaged(manifest.TableName(num), err)
		}
	}
	return h.r, nil
}

// install makes a new state the current one. The caller holds mu, and has to
// call the function that is returned after letting go of it.
func (db *DB) install(version *levels.Version) (clean func()) {
	next := &state{version: version, refs: 1}
	if db.mem != nil {
		next.lists = append(next.lists, db.mem.list)
	}
	for i := len(db.waiting) - 1; i >= 0; i-- {
		next.lists = append(next.lists, db.waiting[i].list)
	}
	for _, f := range version.Files() {
		if db.tables[f.Num] == nil {
			db.tables[f.Num] = &handle{}
		}
		db.tables[f.Num].refs++
	}
	old := db.state
	db.state = next
	db.cond.Broadcast()
	if old == nil {
		return func() {}
	}
	return db.unref(old)
}

// unref gives a state back. The caller holds mu, and calls the function that
// is returned later.
func (db *DB) unref(s *state) (clean func()) {
	if s.refs--; s.refs > 0 {
		return func() {}
	}
	gone := map[uint64]*handle{}
	for _, f := range s.version.Files() {
		h := db.tables[f.Num]
		if h == nil {
			continue // the store was closed in the meantime
		}
		if h.refs--; h.refs == 0 {
			gone[f.Num] = h
			delete(db.tables, f.Num)
		}
	}
	return func() {
		for num, h := range gone {
			h.close()
			db.cache.Forget(num)
			// If this fails the next Open does it.
			_ = db.fs.Remove(db.path(manifest.TableName(num)))
		}
	}
}

func (h *handle) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.r != nil {
		_ = h.r.Close()
	}
	h.r, h.gone = nil, true
}

// view is a state together with the number of the last write that counts.
type view struct {
	*state
	db  *DB
	seq uint64
}

// view returns what can be read now, or what a snapshot saw.
func (db *DB) view(snap *Snapshot) (view, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return view{}, ErrClosed
	}
	seq := db.seq.Load()
	if snap != nil {
		if _, ok := db.snapshots[snap]; !ok {
			return view{}, ErrClosed
		}
		seq = snap.seq
	}
	db.state.refs++
	return view{db.state, db, seq}, nil
}

func (v view) release() {
	v.db.mu.Lock()
	clean := v.db.unref(v.state)
	v.db.mu.Unlock()
	clean()
}

// Get returns the value of a key, or ErrNotFound.
func (db *DB) Get(k []byte) ([]byte, error) { return db.get(k, nil) }

func (db *DB) get(k []byte, snap *Snapshot) ([]byte, error) {
	v, err := db.view(snap)
	if err != nil {
		return nil, err
	}
	defer v.release()
	db.count.gets.Add(1)
	found, value, err := v.find(k, nil)
	if err != nil {
		return nil, err
	}
	if found == nil || key.KindOf(found) == key.Delete {
		return nil, ErrNotFound
	}
	// The original may be part of a block that others read.
	return append([]byte{}, value...), nil
}

// Has reports whether a key is there.
func (db *DB) Has(k []byte) (bool, error) {
	_, err := db.Get(k)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// find returns the newest version of a key that the view can see, also if it
// is a deletion. If step is not nil it is told about every place.
func (v view) find(user []byte, step func(Step)) (found, value []byte, err error) {
	target := key.Make(user, v.seq, key.Set)
	for _, l := range v.lists {
		it := l.Iter()
		it.SeekGE(target)
		hit := it.Valid() && bytes.Equal(key.User(it.Key()), user)
		if step != nil {
			step(memoryStep(hit, it))
		}
		if hit {
			return it.Key(), it.Value(), nil
		}
	}
	hash := bloom.Hash(user)
	for level, runs := range v.version.Levels {
		for _, run := range runs {
			var probe table.Probe
			f := run.Find(user)
			if f != nil {
				if found, value, err = v.db.lookup(f, target, hash, &probe); err != nil {
					return nil, nil, err
				}
			}
			if step != nil {
				step(tableStep(level, run, f, probe, found))
			}
			if found != nil {
				return found, value, nil
			}
		}
	}
	return nil, nil, nil
}

func (db *DB) lookup(f *levels.File, target []byte, hash uint64, probe *table.Probe) (found, value []byte, err error) {
	r, err := db.table(f.Num)
	if err != nil {
		return nil, nil, err
	}
	found, value, err = r.Get(target, hash, probe)
	db.count.asked.Add(1)
	switch {
	case probe.Filtered:
		db.count.filtered.Add(1)
	case found == nil && err == nil:
		db.count.missed.Add(1)
	}
	return found, value, damaged(manifest.TableName(f.Num), err)
}

// damaged marks errors about the content of files.
func damaged(name string, err error) error {
	if errors.Is(err, ErrCorrupt) {
		return err
	}
	if errors.Is(err, table.ErrCorrupt) || errors.Is(err, manifest.ErrCorrupt) {
		return &fileError{name, err}
	}
	return err
}

type fileError struct {
	name string
	err  error
}

func (e *fileError) Error() string   { return ErrCorrupt.Error() + ": " + e.name + ": " + e.err.Error() }
func (e *fileError) Unwrap() []error { return []error{ErrCorrupt, e.err} }

// Close ends the work in the background and closes all files. What is only
// in memory stays in the log. Iterators cannot be used any more.
func (db *DB) Close() error {
	db.stop.Store(true)
	db.mu.Lock()
	if db.closed {
		db.mu.Unlock()
		return ErrClosed
	}
	db.closed = true
	db.cond.Broadcast()
	db.mu.Unlock()
	// A write that waited for room gives up now, one that had it ends.
	db.turn.Lock()
	defer db.turn.Unlock()
	db.done.Wait()
	// A merge or flush that was asked for has to see the end, too.
	db.merging.Lock()
	defer db.merging.Unlock()

	var err error
	db.mu.Lock()
	for _, m := range append(db.waiting, db.mem) {
		if m != nil && m.file != nil {
			if db.failed == nil {
				err = errors.Join(err, m.file.Sync())
			}
			err = errors.Join(err, m.file.Close())
		}
	}
	for _, h := range db.tables {
		h.close()
	}
	clear(db.tables)
	if db.man != nil {
		err = errors.Join(err, db.man.Close())
	}
	db.mu.Unlock()
	return errors.Join(err, db.lock.Close())
}
