package stratakeep

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"github.com/betulaydurmuss/stratakeep/internal/batch"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/record"
	"github.com/betulaydurmuss/stratakeep/internal/skip"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Batch collects writes that become visible together, and of which a crash
// leaves all or none.
type Batch struct {
	data []byte
	n    int
	err  error
}

// Put sets a key. The batch copies both slices.
func (b *Batch) Put(k, value []byte) { b.add(key.Set, k, value) }

// Delete removes a key. It need not be there.
func (b *Batch) Delete(k []byte) { b.add(key.Delete, k, nil) }

func (b *Batch) add(kind key.Kind, k, value []byte) {
	if len(k) > MaxKey || len(value) > MaxValue || len(b.data)+len(k)+len(value) > MaxBatch {
		b.err = ErrTooLarge
		return
	}
	if len(b.data) == 0 {
		b.data = append(b.data, make([]byte, batch.Head)...)
	}
	b.data = batch.Append(b.data, kind, k, value)
	b.n++
}

// Len is the number of writes.
func (b *Batch) Len() int { return b.n }

// Reset empties the batch for another use.
func (b *Batch) Reset() { b.data, b.n, b.err = b.data[:0], 0, nil }

// request is a write that waits for its turn.
type request struct {
	data []byte
	n    int
	// check is asked right before the write.
	check func() error
	sync  bool
	done  bool
	err   error
}

// Put sets a key.
func (db *DB) Put(k, value []byte) error {
	var b Batch
	b.Put(k, value)
	return db.Write(&b)
}

// Delete removes a key. It is no error if the key is not there.
func (db *DB) Delete(k []byte) error {
	var b Batch
	b.Delete(k)
	return db.Write(&b)
}

// Write applies a batch. Unless the store was opened with NoSync the writes
// are on the disk when it returns.
func (db *DB) Write(b *Batch) error { return db.write(b, !db.opt.NoSync, nil) }

// Sync returns when all writes so far are on the disk.
func (db *DB) Sync() error { return db.write(&Batch{}, true, nil) }

func (db *DB) write(b *Batch, sync bool, check func() error) error {
	if b.err != nil {
		return b.err
	}
	if db.opt.ReadOnly {
		return ErrReadOnly
	}
	if b.n == 0 && !sync {
		return nil
	}
	// The memtable keeps the bytes, and the caller may use the batch again.
	r := &request{data: bytes.Clone(b.data), n: b.n, check: check, sync: sync}
	db.queue.Lock()
	db.queue.list = append(db.queue.list, r)
	db.queue.Unlock()

	// While one goroutine waits for the disk, others line up here. The next
	// one writes for all of them, so that they share one sync.
	db.turn.Lock()
	defer db.turn.Unlock()
	for !r.done {
		db.group(db.take())
	}
	return r.err
}

// maxGroup limits how much is written with one sync.
const maxGroup = 1 << 20

// take returns requests from the front of the queue. One with a check is only
// taken as the first: it has to see the writes before it.
func (db *DB) take() []*request {
	db.queue.Lock()
	defer db.queue.Unlock()
	list, n, size := db.queue.list, 0, 0
	for n < len(list) && (n == 0 || list[n].check == nil && size < maxGroup) {
		size += len(list[n].data)
		n++
	}
	db.queue.list = list[n:]
	return list[:n:n]
}

// group writes requests with one write and at most one sync.
func (db *DB) group(list []*request) {
	err := db.room()
	if err == nil && list[0].check != nil {
		// Only this one may fail for its check.
		if list[0].err = list[0].check(); list[0].err != nil {
			list[0].done = true
			list = list[1:]
		}
	}
	if err == nil && len(list) > 0 {
		err = db.apply(list)
	}
	for _, r := range list {
		r.done, r.err = true, err
	}
}

// room waits until there is a memtable with room, and starts a new one if
// the current is full.
func (db *DB) room() error {
	db.mu.Lock()
	defer db.mu.Unlock()
	slowed := false
	for {
		runs := len(db.state.version.Levels[0])
		switch {
		case db.closed:
			return ErrClosed
		case db.failed != nil:
			return db.failed
		case !slowed && runs >= 2*db.opt.Runs:
			// Many small waits instead of a long one.
			slowed = true
			db.mu.Unlock()
			db.pause(time.Millisecond)
			db.mu.Lock()
		case db.mem.list.Size() < db.opt.MemtableBytes:
			return nil
		case len(db.waiting) >= 2 || runs >= 3*db.opt.Runs:
			start := time.Now()
			db.cond.Wait()
			db.count.stalled.Add(int64(time.Since(start)))
		default:
			if err := db.rotate(); err != nil {
				return db.fail(err)
			}
		}
	}
}

func (db *DB) pause(d time.Duration) {
	db.count.stalled.Add(int64(d))
	time.Sleep(d)
}

// fail stops all further writes: after an error of the disk nobody can tell
// what the files look like. The caller holds mu.
func (db *DB) fail(err error) error {
	if db.failed == nil {
		db.failed = fmt.Errorf("no more writes until the store is opened again: %w", err)
		db.opt.Log.Error("store failed", "error", err)
		db.cond.Broadcast()
	}
	return db.failed
}

// rotate puts the memtable aside and starts a new one with its own log. The
// caller holds mu.
func (db *DB) rotate() error {
	// The old log has to be complete before anything goes to the new one.
	// Otherwise a crash could take away writes from the middle.
	if err := db.mem.file.Sync(); err != nil {
		return err
	}
	m, err := db.newMemtable(db.next)
	if err != nil {
		return err
	}
	db.next++
	db.waiting = append(db.waiting, db.mem)
	db.mem = m
	db.install(db.state.version)()
	return nil
}

func (db *DB) newMemtable(num uint64) (*memtable, error) {
	f, err := db.fs.Create(db.path(manifest.LogName(num)))
	if err != nil {
		return nil, err
	}
	if err := db.fs.SyncDir(db.dir); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return &memtable{list: skip.New(), log: num, file: f}, nil
}

func (db *DB) apply(list []*request) error {
	var out []byte
	seq, sync := db.seq.Load(), false
	for _, r := range list {
		sync = sync || r.sync
		if r.n > 0 {
			batch.SetSeq(r.data, seq+1)
			seq += uint64(r.n) //nolint:gosec // not negative
			out = record.Append(out, r.data)
		}
	}
	// Only the holder of the turn changes mem.
	if err := writeAll(db.mem.file, out, sync); err != nil {
		db.mu.Lock()
		defer db.mu.Unlock()
		return db.fail(err)
	}
	db.count.logged.Add(int64(len(out)))
	if sync {
		db.count.syncs.Add(1)
	}
	for _, r := range list {
		if r.n > 0 {
			if err := fillList(db.mem.list, r.data); err != nil {
				return err
			}
			db.count.writes.Add(uint64(r.n)) //nolint:gosec // not negative
			db.count.user.Add(int64(len(r.data)))
		}
	}
	db.seq.Store(seq)
	return nil
}

func writeAll(f vfs.File, b []byte, sync bool) error {
	if len(b) > 0 {
		if _, err := f.Write(b); err != nil {
			return err
		}
	}
	if sync {
		return f.Sync()
	}
	return nil
}

// fillList puts the operations of a batch into a list.
func fillList(l *skip.List, data []byte) error {
	return batch.Each(data, func(seq uint64, kind key.Kind, k, value []byte) {
		l.Add(key.Make(k, seq, kind), value)
	})
}
