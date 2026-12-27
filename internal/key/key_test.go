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
