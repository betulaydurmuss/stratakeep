package table

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/bloom"
	"github.com/betulaydurmuss/stratakeep/internal/cache"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

func user(n int) []byte  { return fmt.Appendf(nil, "row/%05d", n) }
func value(n int) []byte { return bytes.Repeat(fmt.Appendf(nil, "%d,", n), 5) }

var small = Options{BlockBytes: 256, FilterBits: 10}

// make writes a table with the even numbers below 2n; every seventh has an
// older version as well, every eleventh is a deletion.
func make2(t *testing.T, fs vfs.FS, n int, opt Options) (Props, *Reader) {
	t.Helper()
	f, err := fs.Create("t.sst")
	if err != nil {
		t.Fatal(err)
	}
	w := NewWriter(f, opt)
	for i := range n {
		kind := key.Set
		if i%11 == 5 {
			kind = key.Delete
		}
		if err := w.Add(key.Make(user(2*i), uint64(1000+i), kind), value(i)); err != nil {
			t.Fatal(err)
		}
		if i%7 == 0 {
			if err := w.Add(key.Make(user(2*i), 5, key.Set), []byte("old")); err != nil {
				t.Fatal(err)
			}
		}
	}
	p, size, err := w.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := f.Size(); got != size {
		t.Errorf("wrote %d bytes, says %d", got, size)
	}
	return p, reopen(t, fs)
}

func reopen(t *testing.T, fs vfs.FS) *Reader {
	t.Helper()
	f, err := fs.Open("t.sst")
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(f, 1, cache.New(1<<20))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGet(t *testing.T) {
	for _, opt := range []Options{small, {BlockBytes: 1, FilterBits: 0}, {BlockBytes: 4096, FilterBits: 10, Compress: true}} {
		const n = 1000
		p, r := make2(t, vfs.NewMem(), n, opt)
		if p.Entries != n+143 || p.Deletes != 91 || string(p.Min) != string(user(0)) || string(p.Max) != string(user(2*n-2)) || p.MinSeq != 5 || p.MaxSeq != 1000+n-1 {
			t.Errorf("%+v", p)
		}
		if opt.Compress != (p.Compressed > 0) {
			t.Error("compressed", p.Compressed)
		}
		filtered := 0
		for i := range 2 * n {
			var probe Probe
			k, v, err := r.Get(key.Make(user(i), key.MaxSeq, key.Set), bloom.Hash(user(i)), &probe)
			if err != nil {
				t.Fatal(err)
			}
			if i%2 == 1 {
				if k != nil {
					t.Fatal("found", i)
				}
				if probe.Filtered {
					filtered++
				}
				continue
			}
			if k == nil || key.Seq(k) != uint64(1000+i/2) || !bytes.Equal(v, value(i/2)) || probe.Blocks != 1 {
				t.Fatal(i, k, probe)
			}
			// As it was before the newest version.
			k, v, _ = r.Get(key.Make(user(i), 999, key.Set), bloom.Hash(user(i)), &probe)
			if old := i/2%7 == 0; old != (string(v) == "old") || old != (k != nil) {
				t.Fatal("old version", i, k)
			}
		}
		if opt.FilterBits > 0 && filtered < n*95/100 {
			t.Error("the filter let through", n-filtered)
		}
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestIter(t *testing.T) {
	const n = 300
	_, r := make2(t, vfs.NewMem(), n, small)
	for _, keep := range []bool{true, false} {
		it := r.Iter(keep)
		count := 0
		for it.First(); it.Valid(); it.Next() {
			count++
		}
		if count != n+43 || it.Err() != nil {
			t.Fatal(count, it.Err())
		}
		for i := range n {
			for _, at := range []int{2*i - 1, 2 * i} {
				if it.SeekGE(key.Make(user(at), key.MaxSeq, key.Set)); !it.Valid() || !bytes.Equal(key.User(it.Key()), user(2*i)) {
					t.Fatal("not before", at)
				}
			}
			if it.SeekLT(key.Make(user(2*i+1), key.MaxSeq, key.Set)); !it.Valid() || !bytes.Equal(key.User(it.Key()), user(2*i)) {
				t.Fatal("before", 2*i+1)
			}
		}
		if it.SeekLT(key.Make(user(0), key.MaxSeq, key.Set)); it.Valid() {
			t.Error("something is before the first")
		}
		if it.SeekGE(key.Make(user(2*n), 0, key.Set)); it.Valid() || it.Err() != nil {
			t.Error("something is behind the last", it.Err())
		}
		if it.Last(); !it.Valid() || !bytes.Equal(key.User(it.Key()), user(2*n-2)) {
			t.Error("last")
		}
	}
}

func TestWriterRefuses(t *testing.T) {
	w := NewWriter(&bytes.Buffer{}, small)
	if _, _, err := w.Finish(); err == nil {
		t.Error("wrote an empty table")
	}
	w = NewWriter(&bytes.Buffer{}, small)
	_ = w.Add(key.Make([]byte("b"), 1, key.Set), nil)
	if err := w.Add(key.Make([]byte("a"), 1, key.Set), nil); !errors.Is(err, ErrOrder) {
		t.Error(err)
	}
}

func TestVerify(t *testing.T) {
	fs := vfs.NewMem()
	p, r := make2(t, fs, 500, small)
	if wrong := r.Verify(); wrong != nil {
		t.Fatal(wrong)
	}
	list, err := r.Blocks(nil)
	if err != nil || len(list) != p.Blocks || string(list[0].First) != string(user(0)) {
		t.Fatal(len(list), err)
	}
	if err := fs.Damage("t.sst", int(list[3].Offset)+9); err != nil {
		t.Fatal(err)
	}
	r = reopen(t, fs)
	if wrong := r.Verify(); len(wrong) != 1 || !strings.Contains(wrong[0], fmt.Sprintf("block at %d", list[3].Offset)) {
		t.Error(wrong)
	}
	got := 0
	if _, err := r.Blocks(func(_, _ []byte) error { got++; return nil }); err != nil || got != int(p.Entries)-list[3].Entries {
		t.Error("the other blocks", got, err)
	}
	it := r.Iter(true)
	for it.First(); it.Valid(); it.Next() {
	}
	if !errors.Is(it.Err(), ErrCorrupt) {
		t.Error(it.Err())
	}
}

// TestDamage changes every byte in turn. None may go unnoticed.
func TestDamage(t *testing.T) {
	fs := vfs.NewMem()
	_, r := make2(t, fs, 60, small)
	size := int(r.Size())
	for at := range size {
		c := fs.Clone()
		if err := c.Damage("t.sst", at); err != nil {
			t.Fatal(err)
		}
		f, _ := c.Open("t.sst")
		r, err := Open(f, 1, nil)
		if err != nil {
			if !errors.Is(err, ErrCorrupt) {
				t.Fatal(at, err)
			}
			continue
		}
		if r.Verify() == nil {
			t.Fatalf("byte %d of %d changed without a trace", at, size)
		}
	}
}

func TestGood(t *testing.T) {
	fs := vfs.NewMem()
	p, r := make2(t, fs, 500, small)
	list, _ := r.Blocks(nil)
	lost := 0
	for _, i := range []int{0, 4, 5, len(list) - 1} {
		if err := fs.Damage("t.sst", int(list[i].Offset)+3); err != nil {
			t.Fatal(err)
		}
		lost += list[i].Entries
	}
	skipped, got := 0, 0
	it := reopen(t, fs).Good(func(err error) {
		if !errors.Is(err, ErrCorrupt) {
			t.Error(err)
		}
		skipped++
	})
	for it.First(); it.Valid(); it.Next() {
		got++
	}
	if skipped != 4 || got != int(p.Entries)-lost || it.Err() != nil {
		t.Error(skipped, got, it.Err())
	}
}
