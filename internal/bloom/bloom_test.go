package bloom

import (
	"fmt"
	"testing"
)

func TestFilter(t *testing.T) {
	for _, bits := range []int{4, 10, 16} {
		for _, n := range []int{1, 100, 20000} {
			var hashes []uint64
			for i := range n {
				hashes = append(hashes, Hash(fmt.Append(nil, "key", i)))
			}
			f := Build(hashes, bits)
			for i, h := range hashes {
				if !Has(f, h) {
					t.Fatalf("%d bits: lost key %d of %d", bits, i, n)
				}
			}
			wrong := 0
			for i := range 20000 {
				if Has(f, Hash(fmt.Append(nil, "other", i))) {
					wrong++
				}
			}
			if rate := float64(wrong) / 20000; rate > Rate(bits)*1.3+0.002 {
				t.Errorf("%d bits, %d keys: wrong %.4f of the time, expected %.4f", bits, n, rate, Rate(bits))
			}
		}
	}
}

func TestNoFilter(t *testing.T) {
	if Build(nil, 10) != nil || Build([]uint64{1}, 0) != nil || Rate(0) != 1 {
		t.Error("made a filter")
	}
	for _, f := range [][]byte{nil, {3}, {0, 0}, {0, 200}} {
		if !Has(f, 1) {
			t.Error("a broken filter must not hide keys", f)
		}
	}
}
