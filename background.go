package stratakeep

import (
	"errors"
	"math"
	"time"

	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/merge"
	"github.com/betulaydurmuss/stratakeep/internal/table"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// errStopped ends a merge when the store is closed.
var errStopped = errors.New("stopped")

// wait blocks until ready returns true. It returns false if the store was
// closed or failed. The caller holds mu.
func (db *DB) wait(ready func() bool) bool {
	for {
		if db.closed || db.failed != nil {
			return false
		}
		if ready() {
			return true
		}
		db.cond.Wait()
	}
}

// flushes turns full memtables into tables, one after the other.
func (db *DB) flushes() {
	defer db.done.Done()
	for {
		db.mu.Lock()
		ok := db.wait(func() bool { return len(db.waiting) > 0 })
		db.mu.Unlock()
		if !ok || !db.report(db.flushOldest()) {
			return
		}
	}
}

// merges works until nothing is left to merge, and waits for more.
func (db *DB) merges() {
	defer db.done.Done()
	for {
		db.mu.Lock()
		ok := db.wait(func() bool { return db.pick(true) != nil })
		db.mu.Unlock()
		if !ok {
			return
		}
		db.merging.Lock()
		db.mu.Lock()
		j := db.pick(false)
		db.mu.Unlock()
		var err error
		if j != nil {
			err = db.merge(j)
		}
		db.merging.Unlock()
		if !db.report(err) {
			return
		}
	}
}

// pick returns the next merge. With look nothing moves on.
func (db *DB) pick(look bool) *levels.Job {
	cursors := db.cursors
	j := db.opt.levels().Pick(db.state.version, &cursors)
	if !look {
		db.cursors = cursors
	}
	return j
}

// report stops the store after an error in the background.
func (db *DB) report(err error) bool {
	if err == nil {
		return true
	}
	if !errors.Is(err, errStopped) {
		db.mu.Lock()
		_ = db.fail(err)
		db.mu.Unlock()
	}
	return false
}

// views are the sequence numbers at which somebody may read. The caller
// holds mu.
func (db *DB) views() []uint64 {
	views := []uint64{db.seq.Load()}
	for s := range db.snapshots {
		views = append(views, s.seq)
	}
	return views
}

func (db *DB) number() uint64 {
	db.mu.Lock()
	defer db.mu.Unlock()
	db.next++
	return db.next - 1
}

// built is what came out of writing tables.
type built struct {
	files   []*levels.File
	bytes   int64
	entries uint64
	dropped uint64
}

// build writes what the keeper keeps into tables of a run. If run is 0 it
// gets the number of the first table.
func (db *DB) build(it merge.Iter, keep *merge.Keeper, level int, run uint64) (b built, err error) {
	var (
		f    vfs.File
		w    *table.Writer
		num  uint64
		last []byte
	)
	finish := func() error {
		props, size, err := w.Finish()
		if err == nil {
			err = f.Sync()
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		f = nil
		b.bytes += size
		b.files = append(b.files, &levels.File{
			Num: num, Level: level, Run: run, Size: size, Entries: props.Entries, Deletes: props.Deletes,
			MinSeq: props.MinSeq, MaxSeq: props.MaxSeq, Min: props.Min, Max: props.Max,
		})
		return nil
	}
	defer func() {
		if err != nil {
			if f != nil {
				_ = f.Close()
				_ = db.fs.Remove(db.path(manifest.TableName(num)))
			}
			db.discard(b.files)
			b = built{}
		}
	}()
	for it.First(); it.Valid(); it.Next() {
		if db.stop.Load() {
			return b, errStopped
		}
		k := it.Key()
		if !keep.Keep(k) {
			b.dropped++
			continue
		}
		// All versions of a key stay in one table: the tables of a run must
		// not share keys.
		if f != nil && w.Size() >= db.opt.TableBytes && !sameUser(last, k) {
			if err := finish(); err != nil {
				return b, err
			}
		}
		if f == nil {
			num = db.number()
			if run == 0 {
				run = num
			}
			if f, err = db.fs.Create(db.path(manifest.TableName(num))); err != nil {
				return b, err
			}
			w = table.NewWriter(f, table.Options{BlockBytes: db.opt.BlockBytes, FilterBits: db.opt.FilterBits, Compress: db.opt.Compress})
		}
		if err := w.Add(k, it.Value()); err != nil {
			return b, err
		}
		last = append(last[:0], k...)
		b.entries++
	}
	if err := it.Err(); err != nil {
		return b, err
	}
	if f != nil {
		if err := finish(); err != nil {
			return b, err
		}
	}
	if len(b.files) > 0 {
		// The names of the tables have to be there before the manifest
		// speaks of them.
		return b, db.fs.SyncDir(db.dir)
	}
	return b, nil
}

func (db *DB) discard(files []*levels.File) {
	for _, f := range files {
		_ = db.fs.Remove(db.path(manifest.TableName(f.Num)))
	}
}

// flushOldest writes the oldest waiting memtable into level 0.
func (db *DB) flushOldest() error {
	start := time.Now()
	db.mu.Lock()
	m, version, views := db.waiting[0], db.state.version, db.views()
	db.mu.Unlock()
	below := &levels.Job{To: 0}
	b, err := db.build(m.list.Iter(), merge.NewKeeper(views, func(user []byte) bool { return below.Older(version, user) }), 0, 0)
	if err != nil {
		return err
	}
	db.mu.Lock()
	log := db.mem.log
	if len(db.waiting) > 1 {
		log = db.waiting[1].log
	}
	clean, err := db.commit(manifest.Edit{Edit: levels.Edit{In: b.files}, Log: log}, func() { db.waiting = db.waiting[1:] })
	if err == nil {
		db.count.flushed.Add(b.bytes)
		db.note(Event{Kind: "flush", Reason: "the memory was full", To: 0, Out: numbers(b.files), BytesIn: m.list.Size(), BytesOut: b.bytes, Entries: b.entries, Dropped: b.dropped, Took: time.Since(start)})
	}
	db.mu.Unlock()
	clean()
	if err != nil {
		return err
	}
	// The entries are in the tables now.
	_ = m.file.Close()
	_ = db.fs.Remove(db.path(manifest.LogName(m.log)))
	return nil
}

// maxManifest is the size at which a manifest is written anew.
const maxManifest = 1 << 20

// commit writes an edit to the manifest and makes the version after it the
// current one. The caller holds mu, and calls clean after letting go of it.
func (db *DB) commit(e manifest.Edit, also func()) (clean func(), err error) {
	nothing := func() {}
	version, err := db.state.version.Apply(e.Edit)
	if err != nil {
		return nothing, err
	}
	e.Next = db.next
	e.Seq = db.seq.Load()
	if err := db.man.Append(e); err != nil {
		return nothing, err
	}
	db.log = max(db.log, e.Log)
	if also != nil {
		also()
	}
	clean = db.install(version)
	if db.man.Size() > maxManifest {
		err = db.rollManifest()
	}
	return clean, err
}

// rollManifest starts a manifest that has only what is still true. The caller
// holds mu.
func (db *DB) rollManifest() error {
	num := db.next
	db.next++
	man, err := manifest.Create(db.fs, db.dir, num, manifest.State{Version: db.state.version, Log: db.log, Next: db.next, Seq: db.seq.Load()})
	if err != nil {
		return err
	}
	if db.man != nil {
		_ = db.man.Close()
	}
	db.man = man
	names, err := db.fs.List(db.dir)
	for _, name := range names {
		if n, ok := manifest.Number(name); ok && n != num {
			_ = db.fs.Remove(db.path(name))
		}
	}
	return err
}

// merge does a job. The caller holds merging.
func (db *DB) merge(j *levels.Job) error {
	start := time.Now()
	e := Event{Kind: "merge", Reason: j.Reason, To: j.To, In: numbers(j.Inputs)}
	out := make([]uint64, len(j.Inputs))
	for i, f := range j.Inputs {
		out[i] = f.Num
		e.BytesIn += f.Size
		if len(e.From) == 0 || e.From[len(e.From)-1] != f.Level {
			e.From = append(e.From, f.Level)
		}
	}
	var b built
	if j.Move {
		moved := *j.Inputs[0]
		moved.Level, moved.Run = j.To, j.Run
		if j.Run == 0 {
			moved.Run = db.number()
		}
		b.files, e.Kind, e.BytesOut, e.Entries = []*levels.File{&moved}, "move", moved.Size, moved.Entries
	} else {
		var err error
		if b, err = db.rewrite(j); err != nil {
			return err
		}
		e.BytesOut, e.Entries, e.Dropped = b.bytes, b.entries, b.dropped
		db.count.mergedIn.Add(e.BytesIn)
		db.count.mergedOut.Add(b.bytes)
	}
	e.Out, e.Took = numbers(b.files), time.Since(start)
	db.mu.Lock()
	clean, err := db.commit(manifest.Edit{Edit: levels.Edit{Out: out, In: b.files}}, nil)
	if err == nil {
		db.note(e)
	}
	db.mu.Unlock()
	clean()
	return err
}

// rewrite merges the tables of a job into new ones.
func (db *DB) rewrite(j *levels.Job) (built, error) {
	v, err := db.view(nil)
	if err != nil {
		return built{}, errStopped
	}
	defer v.release()
	db.mu.Lock()
	views := db.views()
	db.mu.Unlock()
	// Tables of one run are read one after the other.
	runs := map[[2]uint64]*levels.Run{}
	var order [][2]uint64
	for _, f := range j.Inputs {
		at := [2]uint64{uint64(f.Level), f.Run} //nolint:gosec // 0 to 6
		if runs[at] == nil {
			runs[at] = &levels.Run{}
			order = append(order, at)
		}
		runs[at].Files = append(runs[at].Files, f)
	}
	var list []merge.Iter
	for _, at := range order {
		list = append(list, db.chain(runs[at].Files, false))
	}
	keep := merge.NewKeeper(views, func(user []byte) bool { return j.Older(v.version, user) })
	return db.build(merge.New(list...), keep, j.To, j.Run)
}

// chain goes through the tables of a run.
func (db *DB) chain(files []*levels.File, cached bool) *merge.Chain {
	links := make([]merge.Link, len(files))
	for i, f := range files {
		links[i] = merge.Link{Min: f.Min, Max: f.Max, Open: func() (merge.Iter, error) {
			r, err := db.table(f.Num)
			if err != nil {
				return nil, err
			}
			return namedIter{r.Iter(cached), f.Num}, nil
		}}
	}
	return merge.NewChain(links)
}

// namedIter says in its error which table it was.
type namedIter struct {
	*table.Iter
	num uint64
}

func (i namedIter) Err() error { return damaged(manifest.TableName(i.num), i.Iter.Err()) }

func numbers(files []*levels.File) []uint64 {
	list := make([]uint64, len(files))
	for i, f := range files {
		list[i] = f.Num
	}
	return list
}

// Flush writes what is in memory into a table and returns when it is there.
func (db *DB) Flush() error {
	if db.opt.ReadOnly {
		return ErrReadOnly
	}
	db.turn.Lock()
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed || db.failed != nil {
		db.turn.Unlock()
		return errors.Join(db.failed, closedIf(db.closed))
	}
	if db.mem.list.Len() > 0 {
		if err := db.rotate(); err != nil {
			db.turn.Unlock()
			return db.fail(err)
		}
	}
	db.turn.Unlock()
	last := uint64(math.MaxUint64)
	if n := len(db.waiting); n > 0 {
		last = db.waiting[n-1].log
	}
	if !db.wait(func() bool { return len(db.waiting) == 0 || db.waiting[0].log > last }) {
		return errors.Join(db.failed, closedIf(db.closed))
	}
	return nil
}

func closedIf(closed bool) error {
	if closed {
		return ErrClosed
	}
	return nil
}

// Compact merges all tables into one run, without anything that was deleted
// or replaced.
func (db *DB) Compact() error {
	if err := db.Flush(); err != nil {
		return err
	}
	db.merging.Lock()
	defer db.merging.Unlock()
	db.mu.Lock()
	j := db.opt.levels().Whole(db.state.version)
	db.mu.Unlock()
	if j == nil {
		return nil
	}
	err := db.merge(j)
	if errors.Is(err, errStopped) {
		return ErrClosed
	}
	db.report(err)
	return err
}

// Settle returns when there is nothing left to do in the background.
func (db *DB) Settle() error {
	if db.opt.ReadOnly {
		return nil
	}
	db.mu.Lock()
	defer db.mu.Unlock()
	if !db.wait(func() bool { return len(db.waiting) == 0 && db.pick(true) == nil }) {
		return errors.Join(db.failed, closedIf(db.closed))
	}
	return nil
}
