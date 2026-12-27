// Package batch is the form in which writes stand in the log: a sequence
// number, and behind it the operations. The first has that number, every
// other one more than the one before.
package batch

import (
	"encoding/binary"
	"errors"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

// Head is the room for the sequence number in front.
const Head = 8

// ErrBad is returned for a payload that is no batch.
var ErrBad = errors.New("malformed batch")

// Append adds an operation. A deletion has no value.
func Append(dst []byte, kind key.Kind, k, value []byte) []byte {
	dst = append(dst, byte(kind))
	dst = append(binary.AppendUvarint(dst, uint64(len(k))), k...)
	if kind == key.Set {
		dst = append(binary.AppendUvarint(dst, uint64(len(value))), value...)
	}
	return dst
}

// SetSeq writes the number of the first operation.
func SetSeq(b []byte, seq uint64) { binary.LittleEndian.PutUint64(b, seq) }

// Seq reads it.
func Seq(b []byte) uint64 { return binary.LittleEndian.Uint64(b) }

func cut(b []byte) (part, rest []byte, ok bool) {
	n, size := binary.Uvarint(b)
	if size <= 0 || n > uint64(len(b)-size) { //nolint:gosec // never negative
		return nil, nil, false
	}
	end := size + int(n) //nolint:gosec // checked above
	return b[size:end:end], b[end:], true
}

// Each calls f with every operation. The slices share memory with b.
func Each(b []byte, f func(seq uint64, kind key.Kind, k, value []byte)) error {
	if len(b) < Head {
		return ErrBad
	}
	seq := Seq(b)
	for b = b[Head:]; len(b) > 0; seq++ {
		kind := key.Kind(b[0])
		if kind > key.Set {
			return ErrBad
		}
		k, rest, ok := cut(b[1:])
		var value []byte
		if ok && kind == key.Set {
			value, rest, ok = cut(rest)
		}
		if !ok {
			return ErrBad
		}
		f(seq, kind, k, value)
		b = rest
	}
	return nil
}
