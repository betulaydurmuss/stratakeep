package key

import (
	"bytes"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOrder(t *testing.T) {
	want := [][]byte{
		Make(nil, 3, Set),
		Make([]byte("a"), 9, Set), Make([]byte("a"), 9, Delete), Make([]byte("a"), 2, Set),
		Make([]byte("a\x00"), 1, Set), Make([]byte("ab"), 700, Delete), Make([]byte("b"), 1, Set),
	}
	got := slices.Clone(want)
	rand.Shuffle(len(got), func(i, j int) { got[i], got[j] = got[j], got[i] })
	slices.SortFunc(got, Compare)
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("%d: %q, want %q", i, got[i], want[i])
		}
	}
	k := Make([]byte("name"), MaxSeq, Delete)
	if string(User(k)) != "name" || Seq(k) != MaxSeq || KindOf(k) != Delete || KindOf(k).String() != "delete" || Set.String() != "set" {
		t.Error(k)
	}
	if Valid(k[:7]) || Valid([]byte{7, 0, 0, 0, 0, 0, 0, 0}) || !Valid(k) {
		t.Error("valid")
	}
}

func TestSeparator(t *testing.T) {
	if s := Separator(Make([]byte("apple pie"), 4, Set), Make([]byte("cherry"), 4, Set)); string(User(s)) != "b" {
		t.Errorf("%q", s)
	}
	for range 20000 {
		word := func() []byte {
			b := make([]byte, rand.IntN(4))
			for i := range b {
				b[i] = []byte{0, 1, 'a', 'b', 'd', 254, 255}[rand.IntN(7)]
			}
			return Make(b, rand.Uint64N(4), Set)
		}
		a, b := word(), word()
		if Compare(a, b) >= 0 {
			continue
		}
		if s := Separator(a, b); Compare(a, s) > 0 || Compare(s, b) >= 0 {
			t.Fatalf("%q is not between %q and %q", s, a, b)
		}
	}
}
