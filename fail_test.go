package stratakeep

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

var errDisk = errors.New("disk full")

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
