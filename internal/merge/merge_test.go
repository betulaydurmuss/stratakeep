package merge

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/skip"
)

func ik(n int, seq uint64) []byte { return key.Make(fmt.Appendf(nil, "%04d", n), seq, key.Set) }

// walk checks an iterator against the sorted keys that it should have.
func walk(t *testing.T, it Iter, want [][]byte) {
	t.Helper()
	i := 0
	for it.First(); it.Valid(); it.Next() {
		if i >= len(want) || key.Compare(it.Key(), want[i]) != 0 {
			t.Fatalf("%d: %q", i, it.Key())
		}
		i++
	}
	if i != len(want) || it.Err() != nil {
		t.Fatal(i, "of", len(want), it.Err())
	}
	for n := range 210 {
		k := ik(n, uint64(rand.IntN(3)))
		at, _ := slices.BinarySearchFunc(want, k, key.Compare)
		if it.SeekGE(k); it.Valid() != (at < len(want)) || it.Valid() && key.Compare(it.Key(), want[at]) != 0 {
			t.Fatalf("not before %q", k)
		}
		if it.Valid() {
			if it.Next(); it.Valid() != (at+1 < len(want)) || it.Valid() && key.Compare(it.Key(), want[at+1]) != 0 {
				t.Fatalf("behind %q", k)
			}
		}
		if it.SeekLT(k); it.Valid() != (at > 0) || it.Valid() && key.Compare(it.Key(), want[at-1]) != 0 {
			t.Fatalf("before %q", k)
		}
	}
	if it.Last(); it.Valid() != (len(want) > 0) || it.Valid() && key.Compare(it.Key(), want[len(want)-1]) != 0 {
		t.Fatal("last")
	}
}

func TestMerge(t *testing.T) {
	for range 30 {
		var all [][]byte
		var list []Iter
		for i := range rand.IntN(6) {
			l := skip.New()
			for n := range 200 {
				if rand.IntN(8) == 0 {
					k := ik(n, uint64(i))
					l.Add(k, nil)
					all = append(all, k)
				}
			}
			list = append(list, l.Iter())
		}
		slices.SortFunc(all, key.Compare)
		walk(t, New(list...), all)
	}
}

func TestChain(t *testing.T) {
	for range 30 {
		var all [][]byte
		var links []Link
		n := 0
		for range rand.IntN(5) {
			l := skip.New()
			first := n + rand.IntN(9)
			for n = first; n < first+1+rand.IntN(30); n++ {
				for _, seq := range []uint64{2, 1} {
					l.Add(ik(n, seq), nil)
					all = append(all, ik(n, seq))
				}
			}
			links = append(links, Link{key.User(ik(first, 0)), key.User(ik(n-1, 0)), func() (Iter, error) { return l.Iter(), nil }})
		}
		walk(t, NewChain(links), all)
	}
}

func TestErrorsStop(t *testing.T) {
	broken := errors.New("broken")
	l := skip.New()
	l.Add(ik(1, 1), nil)
	c := NewChain([]Link{
		{[]byte("0001"), []byte("0001"), func() (Iter, error) { return l.Iter(), nil }},
		{[]byte("0002"), []byte("0002"), func() (Iter, error) { return nil, broken }},
	})
	a := New(c)
	n := 0
	for a.First(); a.Valid(); a.Next() {
		n++
	}
	if n != 1 || !errors.Is(a.Err(), broken) {
		t.Error(n, a.Err())
	}
}
