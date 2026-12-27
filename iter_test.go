package stratakeep

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestIter goes back and forth by chance and compares with a sorted list.
func TestIter(t *testing.T) {
	strategies(t, func(t *testing.T, opt *Options) {
		const keys = 150
		r := rand.New(rand.NewPCG(5, 6))
		db, m := memory(t, opt), model{}
		for round := range 40 {
			for range 40 {
				m.step(t, db, r, keys)
			}
			var lower, upper []byte
			if round%4 != 0 {
				lower = []byte(name(r.IntN(keys)))
			}
			if round%5 != 0 {
				upper = []byte(name(r.IntN(keys)))
			}
			var list []string
			for k := range m {
				if (lower == nil || k >= string(lower)) && (upper == nil || k < string(upper)) {
					list = append(list, k)
				}
			}
			slices.Sort(list)
			it, err := db.Iter(lower, upper)
			ok(t, err)
			frozen := m.copy()
			for range 20 {
				m.step(t, db, r, keys) // the iterator must not see these
			}
			at := -1
			var moves []string
			for range 300 {
				move := r.IntN(8)
				switch {
				case move == 0:
					it.First()
					at = 0
				case move == 1:
					it.Last()
					at = len(list) - 1
				case move == 2:
					k := name(r.IntN(keys))
					it.Seek([]byte(k))
					at, _ = slices.BinarySearch(list, k)
				case at < 0 || at >= len(list):
					continue
				case move < 6:
					it.Next()
					at++
				default:
					it.Prev()
					at--
				}
				moves = append(moves, fmt.Sprint(move))
				inside := at >= 0 && at < len(list)
				if it.Valid() != inside || inside && (string(it.Key()) != list[at] || string(it.Value()) != frozen[list[at]]) {
					t.Fatalf("after %v: %v %q, want %d of %d", moves, it.Valid(), it.Key(), at, len(list))
				}
			}
			ok(t, it.Close())
		}
	})
}

func TestIterEnds(t *testing.T) {
	db := memory(t, nil)
	it, err := db.Iter(nil, nil)
	ok(t, err)
	for _, f := range []func(){it.First, it.Last, it.Next, it.Prev, func() { it.Seek([]byte("x")) }} {
		if f(); it.Valid() || it.Err() != nil {
			t.Error("found something", it.Err())
		}
	}
	ok(t, it.Close())
	if it.First(); !errors.Is(it.Err(), ErrClosed) {
		t.Error(it.Err())
	}
	late, err := db.Iter(nil, nil)
	ok(t, err)
	ok(t, db.Close())
	_ = late.Close() // must not fall over
	if _, err := db.Iter(nil, nil); !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
}

func TestScan(t *testing.T) {
	db := memory(t, nil)
	for _, k := range []string{"a", "b/1", "b/2", "b\xff", "c", "\xff\xff", "\xff\xffz"} {
		ok(t, db.Put([]byte(k), nil))
	}
	for prefix, want := range map[string]string{"b/": `["b/1" "b/2"]`, "b": `["b/1" "b/2" "b\xff"]`, "b\xff": `["b\xff"]`, "\xff\xff": `["\xff\xff" "\xff\xffz"]`, "x": "[]"} {
		var got []string
		lower, upper := Prefix([]byte(prefix))
		ok(t, db.Scan(lower, upper, func(k, _ []byte) error { got = append(got, string(k)); return nil }))
		if fmt.Sprintf("%q", got) != want {
			t.Errorf("%q: %q", prefix, got)
		}
	}
	n := 0
	ok(t, db.Scan(nil, nil, func(_, _ []byte) error {
		if n++; n == 2 {
			return ErrStop
		}
		return nil
	}))
	broken := errors.New("broken")
	if err := db.Scan(nil, nil, func(_, _ []byte) error { return broken }); n != 2 || !errors.Is(err, broken) {
		t.Error(n, err)
	}
}
