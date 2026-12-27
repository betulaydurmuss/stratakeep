// Package key orders the versions of keys. An internal key is the key of the
// user followed by eight bytes that hold a sequence number and a kind. Keys
// sort upwards, the versions of one key from the newest to the oldest.
package key

import (
	"bytes"
	"encoding/binary"
)

// Kind says what a version does to its key.
type Kind uint8

// The kinds. A lookup starts with Set since it sorts before Delete.
const (
	Delete Kind = 0
	Set    Kind = 1
)

func (k Kind) String() string {
	if k == Delete {
		return "delete"
	}
	return "set"
}

// MaxSeq is the largest sequence number that fits.
const MaxSeq = 1<<56 - 1

const tail = 8

// Append adds the internal key to dst.
func Append(dst, user []byte, seq uint64, kind Kind) []byte {
	dst = append(dst, user...)
	return binary.LittleEndian.AppendUint64(dst, seq<<8|uint64(kind))
}

// Make returns a new internal key.
func Make(user []byte, seq uint64, kind Kind) []byte {
	return Append(make([]byte, 0, len(user)+tail), user, seq, kind)
}

// Valid reports whether k is long enough and of a known kind.
func Valid(k []byte) bool { return len(k) >= tail && k[len(k)-tail] <= byte(Set) }

// User returns the key of the user.
func User(k []byte) []byte { return k[: len(k)-tail : len(k)-tail] }

func trailer(k []byte) uint64 { return binary.LittleEndian.Uint64(k[len(k)-tail:]) }

// Seq returns the sequence number.
func Seq(k []byte) uint64 { return trailer(k) >> 8 }

// KindOf returns the kind.
func KindOf(k []byte) Kind { return Kind(trailer(k) & 0xff) } //nolint:gosec // the lowest byte

// Compare orders internal keys.
func Compare(a, b []byte) int {
	if c := bytes.Compare(User(a), User(b)); c != 0 {
		return c
	}
	switch x, y := trailer(a), trailer(b); {
	case x > y:
		return -1
	case x < y:
		return 1
	}
	return 0
}

// Separator returns a short internal key that is not before a, but before b.
// An index needs no more than that to tell two blocks apart.
func Separator(a, b []byte) []byte {
	x, y := User(a), User(b)
	n := 0
	for n < len(x) && n < len(y) && x[n] == y[n] {
		n++
	}
	if n < len(x) && n < len(y) && x[n]+1 < y[n] {
		short := append(append([]byte{}, x[:n]...), x[n]+1)
		return Make(short, MaxSeq, Set)
	}
	return bytes.Clone(a)
}
