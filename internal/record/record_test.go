package record

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func three() []byte {
	b := Append(nil, []byte("one"))
	b = Append(b, bytes.Repeat([]byte("two"), 1000))
	return Append(b, []byte{0})
}

// read returns how many records can be read, and why it stopped.
func read(b []byte) (int, error) {
	r := NewReader(b)
	for n := 0; ; n++ {
		if _, err := r.Next(); err != nil {
			return n, err
		}
	}
}

func TestRoundTrip(t *testing.T) {
	r := NewReader(three())
	for _, want := range []string{"one", string(bytes.Repeat([]byte("two"), 1000)), "\x00"} {
		if p, err := r.Next(); err != nil || string(p) != want {
			t.Fatal(err, len(p))
		}
	}
	if _, err := r.Next(); !errors.Is(err, io.EOF) || r.Offset() != int64(len(three())) {
		t.Error(err, r.Offset())
	}
}

func TestDamage(t *testing.T) {
	b := three()
	for cut := range len(b) {
		n, err := read(b[:cut])
		var d *Damage
		switch {
		case cut == 0 || cut == 11 || cut == 11+3008:
			if !errors.Is(err, io.EOF) {
				t.Fatal(cut, err)
			}
		case !errors.As(err, &d) || d.More || d.Offset+d.Left != int64(cut):
			t.Fatal(cut, n, err)
		}
	}
	for _, at := range []int{0, 8, 11, 200} {
		c := bytes.Clone(b)
		c[at] ^= 1
		n, err := read(c)
		var d *Damage
		if !errors.As(err, &d) || !d.More || n != min(at/11, 1) || d.Error() == "" {
			t.Error(at, n, err)
		}
	}
	// A file that grew without its content.
	var d *Damage
	if n, err := read(append(three(), make([]byte, 100)...)); n != 3 || !errors.As(err, &d) || d.More || d.Left != 100 {
		t.Error(n, err)
	}
}

func FuzzReader(f *testing.F) {
	f.Add(three())
	f.Fuzz(func(t *testing.T, b []byte) {
		r := NewReader(b)
		var again []byte
		for {
			p, err := r.Next()
			if err != nil {
				break
			}
			again = Append(again, p)
		}
		if !bytes.Equal(again, b[:r.Offset()]) {
			t.Error("reads something else than was written")
		}
	})
}
