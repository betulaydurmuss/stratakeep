package stratakeep

import (
	"errors"
	"math/rand/v2"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

var errDisk = errors.New("disk full")

// TestDiskFails lets every change fail from some time on. What was written
// before has to be there, and nothing may hang.
func TestDiskFails(t *testing.T) {
	for stop := int64(20); stop < 900; stop += 37 {
		sys, n := vfs.NewMem(), atomic.Int64{}
		sys.Hook = func(string, string) error {
			if n.Add(1) > stop {
				return errDisk
			}
			return nil
		}
		db, err := OpenOn(sys, "d", tiny(Leveled))
		ok(t, err)
		r, m := rand.New(rand.NewPCG(uint64(stop), 1)), model{}
		var failed error
		var last string
		for i := 0; failed == nil; i++ {
			k, v := name(r.IntN(100)), name(i)
			if failed = db.Put([]byte(k), []byte(v)); failed == nil {
				m[k] = v
			}
			last = k
		}
		if !errors.Is(failed, errDisk) {
			t.Fatal(failed)
		}
		if err := db.Put([]byte("again"), nil); err == nil || !strings.Contains(err.Error(), "opened again") {
			t.Error(err)
		}
		if db.Flush() == nil || db.Compact() == nil || db.Stats().Failed == "" {
			t.Error("goes on as if nothing had happened")
		}
		m.same(t, db, 100)
		_ = db.Close()
		sys.Hook = nil
		if db, err = OpenOn(sys, "d", tiny(Leveled)); err != nil {
			t.Fatal(stop, err)
		}
		// The write that failed may be there or not.
		if v, err := db.Get([]byte(last)); err == nil {
			m[last] = string(v)
		} else {
			delete(m, last)
		}
		m.same(t, db, 100)
		ok(t, db.Close())
	}
}

func TestCloseWhileWritersWait(t *testing.T) {
	sys := vfs.NewMem()
	release := make(chan struct{})
	sys.Hook = func(op, name string) error {
		if op == "create" && strings.HasSuffix(name, manifest.TableExt) {
			<-release // the first flush takes its time
		}
		return nil
	}
	db, err := OpenOn(sys, "d", tiny(Leveled))
	ok(t, err)
	stopped := make(chan error)
	go func() {
		for i := 0; ; i++ {
			if err := db.Put([]byte(name(i)), make([]byte, 100)); err != nil {
				stopped <- err
				return
			}
		}
	}()
	for db.Stats().Waiting < 2 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(5 * time.Millisecond)
	closed := make(chan error)
	go func() { closed <- db.Close() }()
	if err := <-stopped; !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
	close(release)
	ok(t, <-closed)
}

func damagedStore(t *testing.T) *vfs.Mem {
	t.Helper()
	sys := vfs.NewMem()
	db, err := OpenOn(sys, "d", tiny(Leveled))
	ok(t, err)
	for i := range 200 {
		ok(t, db.Put([]byte(name(i)), []byte(name(i))))
	}
	ok(t, db.Compact())
	ok(t, db.Put([]byte("log"), []byte("only")))
	ok(t, db.Close())
	return sys
}

func find(t *testing.T, sys *vfs.Mem, ext string) string {
	t.Helper()
	names, _ := sys.List("d")
	for _, n := range names {
		if strings.HasSuffix(n, ext) {
			return "d/" + n
		}
	}
	t.Fatal("no file", ext)
	return ""
}

func TestDamagedTable(t *testing.T) {
	sys := damagedStore(t)
	name0 := find(t, sys, ".sst")
	ok(t, sys.Damage(name0, 20))
	db, err := OpenOn(sys, "d", tiny(Leveled))
	ok(t, err)
	if _, err := db.Get([]byte(name(0))); !errors.Is(err, ErrCorrupt) || !strings.Contains(err.Error(), name0[2:]) {
		t.Error(err)
	}
	want(t, db.Get, name(199), name(199))
	if err := db.Scan(nil, nil, func(_, _ []byte) error { return nil }); !errors.Is(err, ErrCorrupt) {
		t.Error(err)
	}
	if err := db.Compact(); !errors.Is(err, ErrCorrupt) {
		t.Error("merged a damaged table", err)
	}
	ok(t, db.Close())
}

func TestMissingFiles(t *testing.T) {
	for _, ext := range []string{".sst", manifest.Current} {
		sys := damagedStore(t)
		ok(t, sys.Remove(find(t, sys, ext)))
		if _, err := OpenOn(sys, "d", nil); !errors.Is(err, ErrCorrupt) {
			t.Error(ext, err)
		}
	}
	// A later log without the one that the manifest asks for.
	sys := damagedStore(t)
	log := find(t, sys, ".log")
	ok(t, sys.Rename(log, "d/999999.log"))
	if _, err := OpenOn(sys, "d", nil); !errors.Is(err, ErrCorrupt) {
		t.Error("log", err)
	}
}

func TestCutLog(t *testing.T) {
	sys := damagedStore(t)
	log := find(t, sys, ".log")
	data, err := vfs.ReadFile(sys, log)
	ok(t, err)
	ok(t, vfs.WriteFile(sys, log, append(data, 1, 2, 3)))
	db, err := OpenOn(sys, "d", nil)
	ok(t, err)
	if r := db.Recovered(); r.Writes != 1 || r.Lost != 3 {
		t.Errorf("%+v", r)
	}
	want(t, db.Get, "log", "only")
	ok(t, db.Close())
}
