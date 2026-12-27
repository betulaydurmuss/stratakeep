package batch

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

func sample() []byte {
	b := make([]byte, Head)
	SetSeq(b, 41)
	b = Append(b, key.Set, []byte("a"), []byte("one"))
	b = Append(b, key.Delete, []byte("b"), []byte("no value"))
	return Append(b, key.Set, nil, nil)
}

func TestEach(t *testing.T) {
	var got string
	err := Each(sample(), func(seq uint64, kind key.Kind, k, v []byte) { got += fmt.Sprintf("%d %v %q %q; ", seq, kind, k, v) })
	if err != nil || got != `41 set "a" "one"; 42 delete "b" ""; 43 set "" ""; ` || Seq(sample()) != 41 {
		t.Error(err, got)
	}
	for _, bad := range [][]byte{nil, {1, 2, 3}, sample()[:len(sample())-1], sample()[:Head+3], append(sample(), 7, 1, 1)} {
		if Each(bad, func(uint64, key.Kind, []byte, []byte) {}) == nil {
			t.Error("took", bad)
		}
	}
}

func FuzzEach(f *testing.F) {
	f.Add(sample())
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) < Head {
			return
		}
		again := bytes.Clone(b[:Head])
		err := Each(b, func(_ uint64, kind key.Kind, k, v []byte) { again = Append(again, kind, k, v) })
		if err != nil {
			return
		}
		n, m := 0, 0
		_ = Each(b, func(uint64, key.Kind, []byte, []byte) { n++ })
		if Each(again, func(uint64, key.Kind, []byte, []byte) { m++ }) != nil || n != m {
			t.Error("does not read back")
		}
	})
}
