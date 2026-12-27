package skip

import (
	"fmt"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

func k(n int) []byte { return key.Make(fmt.Appendf(nil, "%05d", n), 1, key.Set) }

func TestList(t *testing.T) {
	l := New()
	it := l.Iter()
	for _, f := range []func(){it.First, it.Last, func() { it.SeekGE(k(1)) }, func() { it.SeekLT(k(1)) }} {
		if f(); it.Valid() {
			t.Error("found something in an empty list")
		}
	}
	const n = 5000
	for _, i := range rand.Perm(n) {
		l.Add(k(i*2), fmt.Append(nil, i))
	}
	if l.Len() != n || l.Size() < n*20 {
		t.Error(l.Len(), l.Size())
	}
	i := 0
	for it.First(); it.Valid(); it.Next() {
		if key.Compare(it.Key(), k(i*2)) != 0 || string(it.Value()) != fmt.Sprint(i) {
			t.Fatal(i, string(it.Key()))
		}
		i++
	}
	if i != n || it.Err() != nil {
		t.Error("went through", i)
	}
	for i := range n {
		if it.SeekGE(k(i*2 - 1)); !it.Valid() || key.Compare(it.Key(), k(i*2)) != 0 {
			t.Fatal("not before", i)
		}
		if it.SeekLT(k(i*2 + 1)); !it.Valid() || key.Compare(it.Key(), k(i*2)) != 0 {
			t.Fatal("before", i)
		}
	}
	if it.SeekLT(k(0)); it.Valid() {
		t.Error("something is before the first")
	}
	if it.SeekGE(k(2 * n)); it.Valid() {
		t.Error("something is behind the last")
	}
	if it.Last(); key.Compare(it.Key(), k(2*n-2)) != 0 {
		t.Error("last", string(it.Key()))
	}
}

func TestReadersDoNotWait(t *testing.T) {
	l := New()
	var wg sync.WaitGroup
	done := make(chan struct{})
	for range 3 {
		wg.Go(func() {
			for {
				seen, last := 0, []byte(nil)
				before := l.Len()
				for it := func() *Iter { it := l.Iter(); it.First(); return it }(); it.Valid(); it.Next() {
					if last != nil && key.Compare(last, it.Key()) >= 0 {
						t.Error("out of order")
						return
					}
					last = it.Key()
					seen++
				}
				if seen < before {
					t.Error("missed entries that were there")
					return
				}
				select {
				case <-done:
					return
				default:
				}
			}
		})
	}
	for _, i := range rand.Perm(3000) {
		l.Add(k(i), nil)
	}
	close(done)
	wg.Wait()
}

// TestSeekWhileAdding looks for the version of a key that was there first
// while newer ones are added, each right in front of it.
func TestSeekWhileAdding(t *testing.T) {
	l := New()
	old := key.Make([]byte("k"), 1, key.Set)
	l.Add(old, nil)
	done := make(chan struct{})
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			it := l.Iter()
			for {
				if it.SeekGE(old); !it.Valid() || key.Seq(it.Key()) != 1 {
					t.Error("found version", key.Seq(it.Key()))
					return
				}
				select {
				case <-done:
					return
				default:
				}
			}
		})
	}
	for seq := uint64(200000); seq > 1; seq-- {
		l.Add(key.Make([]byte("k"), seq, key.Set), nil)
	}
	close(done)
	wg.Wait()
}
