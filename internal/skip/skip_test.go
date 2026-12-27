package skip

import (
	"fmt"
	"math/rand/v2"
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
