package block

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

func k(n int) []byte { return key.Make(fmt.Appendf(nil, "user/%04d", n), uint64(n), key.Set) }

func build(n, every int) []byte {
	w := NewWriter(every)
	for i := range n {
		w.Add(k(2*i), fmt.Append(nil, "v", i))
	}
	if w.Len() != n {
		panic("len")
	}
	size := w.Size()
	b := bytes.Clone(w.Finish())
	if len(b) != size {
		panic("size")
	}
	return b
}

func open(t *testing.T, b []byte) *Iter {
	t.Helper()
	it, err := NewIter(b)
	if err != nil {
		t.Fatal(err)
	}
	return it
}

func TestBlock(t *testing.T) {
	for _, every := range []int{1, 3, 16} {
		for _, n := range []int{1, 2, 16, 17, 100} {
			it := open(t, build(n, every))
			if it.Valid() {
				t.Error("stands somewhere before it was told to")
			}
			i := 0
			for it.First(); it.Valid(); it.Next() {
				if !bytes.Equal(it.Key(), k(2*i)) || string(it.Value()) != fmt.Sprint("v", i) {
					t.Fatalf("%d: %q %q", i, it.Key(), it.Value())
				}
				i++
			}
			if i != n || it.Err() != nil {
				t.Fatal(i, it.Err())
			}
			for i := range n {
				for _, at := range []int{2*i - 1, 2 * i} {
					if it.SeekGE(k(at)); !it.Valid() || !bytes.Equal(it.Key(), k(2*i)) {
						t.Fatal("not before", at)
					}
				}
				for _, at := range []int{2*i + 1, 2*i + 2} {
					if it.SeekLT(k(at)); !it.Valid() || !bytes.Equal(it.Key(), k(2*i)) || string(it.Value()) != fmt.Sprint("v", i) {
						t.Fatal("before", at)
					}
				}
			}
			if it.SeekLT(k(0)); it.Valid() {
				t.Error("something is before the first")
			}
			if it.SeekGE(k(2 * n)); it.Valid() {
				t.Error("something is behind the last")
			}
			if it.Last(); !bytes.Equal(it.Key(), k(2*n-2)) {
				t.Errorf("last: %q", it.Key())
			}
		}
	}
	if one, all := len(build(200, 1)), len(build(200, 16)); all > one*3/4 {
		t.Error("nothing was gained by sharing", one, all)
	}
}

func TestEmpty(t *testing.T) {
	it := open(t, NewWriter(4).Finish())
	for _, f := range []func(){it.First, it.Last, func() { it.SeekGE(k(1)) }, func() { it.SeekLT(k(1)) }} {
		if f(); it.Valid() || it.Err() != nil {
			t.Error("found something", it.Err())
		}
	}
	for _, b := range [][]byte{nil, {1, 0, 0}, {9, 0, 0, 0}} {
		if _, err := NewIter(b); err == nil {
			t.Error("took", b)
		}
	}
}

func FuzzIter(f *testing.F) {
	f.Add(build(20, 4), 3)
	f.Fuzz(func(t *testing.T, b []byte, n int) {
		it, err := NewIter(b)
		if err != nil {
			return
		}
		steps := 0
		for it.First(); it.Valid(); it.Next() {
			if steps++; steps > len(b) {
				t.Fatal("does not end")
			}
		}
		it.SeekGE(k(n))
		it.SeekLT(k(n))
		it.Last()
	})
}
