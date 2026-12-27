package stratakeep

import (
	"errors"
	"math/rand/v2"
	"testing"
)

// TestSnapshots keeps some while the store is written and merged.
func TestSnapshots(t *testing.T) {
	strategies(t, func(t *testing.T, opt *Options) {
		const keys = 120
		type taken struct {
			s *Snapshot
			m model
		}
		r := rand.New(rand.NewPCG(7, 8))
		db, m := memory(t, opt), model{}
		var list []taken
		for i := range 1500 {
			m.step(t, db, r, keys)
			if i%50 == 0 {
				s, err := db.Snapshot()
				ok(t, err)
				list = append(list, taken{s, m.copy()})
			}
			if len(list) > 5 {
				at := r.IntN(len(list))
				list[at].m.same(t, list[at].s, keys)
				list[at].s.Close()
				list = append(list[:at], list[at+1:]...)
			}
		}
		ok(t, db.Compact())
		if n := db.Stats().Snapshots; n != len(list) {
			t.Error(n, "snapshots, want", len(list))
		}
		for _, x := range list {
			x.m.same(t, x.s, keys)
			it, err := x.s.Iter(nil, nil)
			ok(t, err)
			n := 0
			for it.Last(); it.Valid(); it.Prev() {
				n++
			}
			ok(t, it.Close())
			if n != len(x.m) || x.s.Seq() == 0 {
				t.Error("backwards", n, len(x.m))
			}
			x.s.Close()
			if _, err := x.s.Get(nil); !errors.Is(err, ErrClosed) {
				t.Error(err)
			}
		}
		m.same(t, db, keys)
	})
}
