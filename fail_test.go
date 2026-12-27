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
