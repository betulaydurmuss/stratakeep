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
