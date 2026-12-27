// Package lines writes keys and values as lines of JSON, and reads them. Text
// stays text; bytes that are none are written as base64.
package lines

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"
)

type line struct {
	Key     *string `json:"key,omitempty"`
	Key64   []byte  `json:"key64,omitempty"`
	Value   *string `json:"value,omitempty"`
	Value64 []byte  `json:"value64,omitempty"`
}

func split(b []byte) (*string, []byte) {
	if utf8.Valid(b) {
		s := string(b)
		return &s, nil
	}
	return nil, b
}

// Write writes one line.
func Write(w *json.Encoder, k, v []byte) error {
	var l line
	l.Key, l.Key64 = split(k)
	l.Value, l.Value64 = split(v)
	return w.Encode(l)
}

// NewEncoder returns an encoder for Write.
func NewEncoder(w io.Writer) *json.Encoder {
	e := json.NewEncoder(w)
	e.SetEscapeHTML(false)
	return e
}

func join(s *string, b []byte) ([]byte, bool) {
	if s != nil {
		return []byte(*s), b == nil
	}
	return b, b != nil
}

// Read calls f with every line.
func Read(r io.Reader, f func(k, v []byte) error) error {
	d := json.NewDecoder(bufio.NewReader(r))
	d.DisallowUnknownFields()
	for n := 1; ; n++ {
		var l line
		if err := d.Decode(&l); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("entry %d: %w", n, err)
		}
		k, ok1 := join(l.Key, l.Key64)
		v, ok2 := join(l.Value, l.Value64)
		if !ok1 || !ok2 {
			return fmt.Errorf("entry %d: want key or key64, and value or value64", n)
		}
		if err := f(k, v); err != nil {
			return fmt.Errorf("entry %d: %w", n, err)
		}
	}
}
