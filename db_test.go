package stratakeep

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// tiny makes a few hundred writes go through all the levels.
func tiny(strategy string) *Options {
	return &Options{MemtableBytes: 3000, TableBytes: 1500, BlockBytes: 200, LevelBytes: 4000, Growth: 3, Runs: 2, Strategy: strategy, CacheBytes: 1 << 16}
}

func strategies(t *testing.T, f func(t *testing.T, opt *Options)) {
	for _, s := range []string{Leveled, Tiered} {
		t.Run(s, func(t *testing.T) { f(t, tiny(s)) })
	}
}

func memory(t *testing.T, opt *Options) *DB {
	t.Helper()
	db, err := OpenMemory(opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func want(t *testing.T, get func([]byte) ([]byte, error), k, value string) {
	t.Helper()
	v, err := get([]byte(k))
	if err != nil || string(v) != value {
		t.Fatalf("%s is %q, %v; want %q", k, v, err, value)
	}
}

func gone(t *testing.T, get func([]byte) ([]byte, error), k string) {
	t.Helper()
	if v, err := get([]byte(k)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%s is %q, %v", k, v, err)
	}
}

func name(i int) string { return fmt.Sprintf("key%04d", i) }

func TestBasics(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "store")
	db, err := Open(dir, nil)
	ok(t, err)
	ok(t, db.Put([]byte("a"), []byte("one")))
	ok(t, db.Put([]byte("a"), []byte("two")))
	ok(t, db.Put(nil, []byte("the empty key")))
	ok(t, db.Put([]byte("empty"), nil))
	want(t, db.Get, "a", "two")
	want(t, db.Get, "", "the empty key")
	want(t, db.Get, "empty", "")
	ok(t, db.Delete([]byte("a")))
	ok(t, db.Delete([]byte("never there")))
	gone(t, db.Get, "a")
	if has, err := db.Has([]byte("empty")); !has || err != nil {
		t.Error(has, err)
	}
	if has, err := db.Has([]byte("a")); has || err != nil {
		t.Error(has, err)
	}
	if _, err := Open(dir, nil); !errors.Is(err, ErrLocked) {
		t.Error("opened twice", err)
	}
	ok(t, db.Close())
	for _, err := range []error{db.Close(), db.Put(nil, nil), db.Flush(), db.Compact(), db.Settle()} {
		if !errors.Is(err, ErrClosed) {
			t.Error(err)
		}
	}
	if _, err := db.Get(nil); !errors.Is(err, ErrClosed) {
		t.Error(err)
	}

	db, err = Open(dir, nil)
	ok(t, err)
	if r := db.Recovered(); r.Logs != 1 || r.Writes != 6 || r.Lost != 0 {
		t.Errorf("%+v", r)
	}
	want(t, db.Get, "", "the empty key")
	gone(t, db.Get, "a")
	ok(t, db.Close())
}

func TestOptions(t *testing.T) {
	for _, o := range []Options{{Strategy: "x"}, {Runs: 1}, {Growth: 1}, {TableBytes: -1}, {FilterBits: 99}, {BlockBytes: 1 << 30}} {
		if _, err := OpenMemory(&o); err == nil {
			t.Errorf("took %+v", o)
		}
	}
	if _, err := Open(t.TempDir(), &Options{MustExist: true}); !errors.Is(err, ErrNoStore) {
		t.Error(err)
	}
	if _, err := Open(filepath.Join(t.TempDir(), "none"), &Options{ReadOnly: true}); !errors.Is(err, ErrNoStore) {
		t.Error(err)
	}
}

func TestReadOnly(t *testing.T) {
	sys := vfs.NewMem()
	db, err := OpenOn(sys, "d", nil)
	ok(t, err)
	ok(t, db.Put([]byte("a"), []byte("in a table")))
	ok(t, db.Flush())
	ok(t, db.Put([]byte("b"), []byte("in the log")))
	ok(t, db.Close())
	before, _ := sys.List("d")
	db, err = OpenOn(sys, "d", &Options{ReadOnly: true})
	ok(t, err)
	want(t, db.Get, "a", "in a table")
	want(t, db.Get, "b", "in the log")
	for _, err := range []error{db.Put(nil, nil), db.Flush(), db.Compact(), db.Update(func(tx *Tx) error { tx.Put(nil, nil); return nil })} {
		if !errors.Is(err, ErrReadOnly) {
			t.Error(err)
		}
	}
	ok(t, db.Close())
	if after, _ := sys.List("d"); fmt.Sprint(before) != fmt.Sprint(after) {
		t.Error("files changed:", before, after)
	}
}

func TestTooLarge(t *testing.T) {
	db := memory(t, nil)
	if err := db.Put(make([]byte, MaxKey+1), nil); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
	var b Batch
	b.Put(make([]byte, MaxKey+1), nil)
	b.Put([]byte("a"), nil)
	if err := db.Write(&b); !errors.Is(err, ErrTooLarge) {
		t.Error(err)
	}
	gone(t, db.Get, "a")
	big := make([]byte, 5<<20)
	ok(t, db.Put([]byte("big"), big))
	ok(t, db.Compact())
	if v, err := db.Get([]byte("big")); err != nil || len(v) != len(big) {
		t.Error(len(v), err)
	}
}

// model is what the store should have.
type model map[string]string

func (m model) copy() model {
	c := model{}
	for k, v := range m {
		c[k] = v
	}
	return c
}

// step does the same random writes to a store and to the model.
func (m model) step(t *testing.T, db *DB, r *rand.Rand, keys int) {
	t.Helper()
	var b Batch
	for range 1 + r.IntN(4) {
		k := name(r.IntN(keys))
		if r.IntN(4) == 0 {
			b.Delete([]byte(k))
			delete(m, k)
		} else {
			v := fmt.Sprint(r.Uint32(), "-", k, "-", r.Uint64())
			b.Put([]byte(k), []byte(v))
			m[k] = v
		}
	}
	ok(t, db.Write(&b))
}

// same compares a store or a snapshot with the model, key by key and in order.
func (m model) same(t *testing.T, src interface {
	Get([]byte) ([]byte, error)
	Scan(lower, upper []byte, f func(k, v []byte) error) error
}, keys int) {
	t.Helper()
	for i := range keys {
		if v, there := m[name(i)]; there {
			want(t, src.Get, name(i), v)
		} else {
			gone(t, src.Get, name(i))
		}
	}
	n, last := 0, ""
	ok(t, src.Scan(nil, nil, func(k, v []byte) error {
		if m[string(k)] != string(v) || string(k) <= last {
			return fmt.Errorf("scan has %q after %q as %q", k, last, v)
		}
		n, last = n+1, string(k)
		return nil
	}))
	if n != len(m) {
		t.Fatalf("scan has %d keys, want %d", n, len(m))
	}
}

// TestModel lets chance write, open again and merge, and compares all of the
// store with a map from time to time.
func TestModel(t *testing.T) {
	strategies(t, func(t *testing.T, opt *Options) {
		const keys = 300
		r := rand.New(rand.NewPCG(1, 2))
		sys, m := vfs.NewMem(), model{}
		db, err := OpenOn(sys, "d", opt)
		ok(t, err)
		deepest := 0
		for i := range 2600 {
			m.step(t, db, r, keys)
			switch {
			case i%400 == 399:
				ok(t, db.Close())
				opt.Compress = !opt.Compress
				db, err = OpenOn(sys, "d", opt)
				ok(t, err)
				m.same(t, db, keys)
			case i%1300 == 1299:
				ok(t, db.Compact())
				m.same(t, db, keys)
			case i%90 == 0:
				m.same(t, db, keys)
			}
			for l, level := range db.Stats().Levels {
				if len(level.Runs) > 0 {
					deepest = max(deepest, l)
				}
			}
		}
		ok(t, db.Settle())
		m.same(t, db, keys)
		if deepest < 3 {
			t.Error("only came to level", deepest)
		}
		ok(t, db.Compact())
		// Everything that was replaced is gone.
		s := db.Stats()
		var entries uint64
		for _, l := range s.Levels {
			for _, run := range l.Runs {
				for _, f := range run.Files {
					entries += f.Entries
				}
			}
		}
		if entries != uint64(len(m)) {
			t.Errorf("%d entries for %d keys", entries, len(m))
		}
		ok(t, db.Close())
	})
}

// TestStrategiesTakeOver opens a store with the other strategy again and again.
func TestStrategiesTakeOver(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	sys, m := vfs.NewMem(), model{}
	for i := range 12 {
		db, err := OpenOn(sys, "d", tiny([]string{Leveled, Tiered}[i%2]))
		ok(t, err)
		for range 250 {
			m.step(t, db, r, 200)
		}
		m.same(t, db, 200)
		ok(t, db.Settle())
		m.same(t, db, 200)
		ok(t, db.Close())
	}
}

func TestFilesGoAway(t *testing.T) {
	sys := vfs.NewMem()
	db, err := OpenOn(sys, "d", tiny(Leveled))
	ok(t, err)
	for i := range 3000 {
		ok(t, db.Put([]byte(name(i%100)), []byte(name(i))))
	}
	ok(t, db.Compact())
	ok(t, db.Settle())
	s := db.Stats()
	names, _ := sys.List("d")
	// CURRENT, the manifest and the log of the memtable.
	if len(names) != s.Tables()+3 {
		t.Errorf("%d tables, but these files: %v", s.Tables(), names)
	}
	ok(t, db.Close())
}
