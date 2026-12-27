package stratakeep

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/betulaydurmuss/stratakeep/internal/batch"
	"github.com/betulaydurmuss/stratakeep/internal/cache"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/merge"
	"github.com/betulaydurmuss/stratakeep/internal/record"
	"github.com/betulaydurmuss/stratakeep/internal/skip"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Recovery tells what Open found in the logs.
type Recovery struct {
	// Logs is the number of logs that were read, and Writes that of the
	// writes in them.
	Logs   int `json:"logs"`
	Writes int `json:"writes"`
	// Lost is the number of bytes at the end of the last log that were no
	// whole record. After a crash that is a write that had not returned, or
	// any of the last ones with NoSync.
	Lost int64 `json:"lost"`
}

// Open opens the store in a directory, and makes a new one if there is none.
// What a crash left in the logs is put into tables.
func Open(dir string, opt *Options) (*DB, error) { return OpenOn(vfs.OS{}, dir, opt) }

// OpenMemory returns a new store that is gone when it is closed.
func OpenMemory(opt *Options) (*DB, error) { return OpenOn(vfs.NewMem(), "memory", opt) }

// OpenOn is Open on another file system. The tests of this module use it to
// let disks fail.
func OpenOn(sys vfs.FS, dir string, opt *Options) (*DB, error) {
	o, err := opt.fill()
	if err != nil {
		return nil, err
	}
	db := &DB{
		opt: o, fs: sys, dir: dir, cache: cache.New(o.CacheBytes),
		tables: map[uint64]*handle{}, snapshots: map[*Snapshot]struct{}{},
	}
	db.cond = sync.NewCond(&db.mu)
	if !o.MustExist && !o.ReadOnly {
		if err := sys.MkdirAll(dir); err != nil {
			return nil, err
		}
	} else if _, err := sys.List(dir); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoStore, err)
	}
	if db.lock, err = sys.Lock(db.path(manifest.Lock)); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if err := db.open(); err != nil {
		for _, h := range db.tables {
			h.close()
		}
		return nil, errors.Join(err, db.lock.Close())
	}
	return db, nil
}

func (db *DB) open() error {
	state, _, err := manifest.Read(db.fs, db.dir, nil)
	if errors.Is(err, manifest.ErrNone) {
		if db.opt.MustExist || db.opt.ReadOnly {
			return fmt.Errorf("%s: %w", db.dir, err)
		}
		if err := db.empty(); err != nil {
			return err
		}
		state.Next = 1
	} else if err != nil {
		return damaged(manifest.Current, err)
	}
	logs, err := db.files(&state)
	if err != nil {
		return err
	}
	db.next, db.log = state.Next, state.Log
	db.seq.Store(state.Seq)
	db.install(state.Version)
	for i, num := range logs {
		m, err := db.replay(num, i == len(logs)-1)
		if err != nil {
			return err
		}
		if m.list.Len() > 0 {
			db.waiting = append(db.waiting, m)
		}
	}
	db.install(state.Version)
	if db.opt.ReadOnly {
		return nil
	}
	return db.begin()
}

// empty makes sure that a directory without a CURRENT has no store in it.
func (db *DB) empty() error {
	names, err := db.fs.List(db.dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, _, ok := manifest.Parse(name); ok {
			return fmt.Errorf("%w: %s is there, but no CURRENT that tells what it is part of; see the command repair", ErrCorrupt, name)
		}
	}
	return nil
}

// files checks that the tables are there, and returns the logs to read.
func (db *DB) files(state *manifest.State) ([]uint64, error) {
	names, err := db.fs.List(db.dir)
	if err != nil {
		return nil, err
	}
	var logs []uint64
	tables := map[uint64]bool{}
	for _, name := range names {
		num, ext, ok := manifest.Parse(name)
		if !ok {
			num, ok = manifest.Number(name)
		}
		if !ok {
			continue
		}
		// A crash may have left files that the manifest does not know.
		state.Next = max(state.Next, num+1)
		if ext == manifest.TableExt {
			tables[num] = true
		} else if ext == manifest.LogExt && num >= state.Log {
			logs = append(logs, num)
		}
	}
	for _, f := range state.Version.Files() {
		if !tables[f.Num] {
			return nil, fmt.Errorf("%w: %s is missing", ErrCorrupt, manifest.TableName(f.Num))
		}
	}
	slices.Sort(logs)
	if len(logs) > 0 && state.Log > 0 && logs[0] != state.Log {
		return nil, fmt.Errorf("%w: %s is missing, but there are later ones", ErrCorrupt, manifest.LogName(state.Log))
	}
	return logs, nil
}

// replay reads a log into a memtable. Only the last one may end in the
// middle of a record: the others were synced before the next was started.
func (db *DB) replay(num uint64, last bool) (*memtable, error) {
	name := manifest.LogName(num)
	data, err := vfs.ReadFile(db.fs, db.path(name))
	if err != nil {
		return nil, err
	}
	db.found.Logs++
	m := &memtable{list: skip.New(), log: num}
	r := record.NewReader(data)
	for {
		p, err := r.Next()
		if errors.Is(err, io.EOF) {
			return m, nil
		}
		if d := (*record.Damage)(nil); errors.As(err, &d) {
			if !last {
				return nil, fmt.Errorf("%w: %s: %w", ErrCorrupt, name, err)
			}
			db.found.Lost = d.Left
			db.opt.Log.Warn("the log ends in the middle of a write", "log", name, "bytes", d.Left)
			return m, nil
		}
		err = batch.Each(p, func(seq uint64, kind key.Kind, k, value []byte) {
			m.list.Add(key.Make(k, seq, kind), value)
			db.seq.Store(max(db.seq.Load(), seq))
			db.found.Writes++
		})
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrCorrupt, name, err)
		}
	}
}

// begin puts what was in the logs into tables, starts a manifest and a log,
// and lets the work in the background begin.
func (db *DB) begin() error {
	version := db.state.version
	for _, m := range db.waiting {
		below := &levels.Job{To: 0}
		b, err := db.build(m.list.Iter(), merge.NewKeeper([]uint64{db.seq.Load()}, func(user []byte) bool { return below.Older(version, user) }), 0, 0)
		if err != nil {
			return err
		}
		if version, err = version.Apply(levels.Edit{In: b.files}); err != nil {
			return err
		}
		db.count.flushed.Add(b.bytes)
	}
	db.waiting = nil
	db.log = db.next
	db.next++
	db.install(version)
	// The manifest comes before the log. The other way round a crash in
	// between would leave a log behind the one that may have a loose end.
	if err := db.rollManifest(); err != nil {
		return err
	}
	var err error
	if db.mem, err = db.newMemtable(db.log); err != nil {
		return errors.Join(err, db.man.Close())
	}
	db.install(version)
	db.sweep()
	db.done.Add(2)
	go db.flushes()
	go db.merges()
	return nil
}

// sweep removes files that belong to nothing: logs that are in tables, and
// tables of merges that a crash stopped.
func (db *DB) sweep() {
	names, err := db.fs.List(db.dir)
	if err != nil {
		return
	}
	for _, name := range names {
		num, ext, ok := manifest.Parse(name)
		if ok && (ext == manifest.LogExt && num < db.log || ext == manifest.TableExt && db.tables[num] == nil) {
			_ = db.fs.Remove(db.path(name))
		}
	}
}

// Recovered tells what Open found in the logs.
func (db *DB) Recovered() Recovery { return db.found }
