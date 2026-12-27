// Package block packs sorted entries. An entry only holds what its key does
// not share with the one before; every few entries one is written in full, so
// that a search can jump.
package block

import (
	"encoding/binary"
	"errors"
	"slices"
	"sort"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

// ErrBad is returned for a block that makes no sense.
var ErrBad = errors.New("malformed block")

// Writer collects entries in order.
type Writer struct {
	every    int
	buf      []byte
	restarts []uint32
	last     []byte
	n        int
}

// NewWriter writes every so many keys in full.
func NewWriter(every int) *Writer { return &Writer{every: max(every, 1)} }

// Add appends an entry. The keys have to come in order.
func (w *Writer) Add(k, value []byte) {
	shared := 0
	if w.n%w.every == 0 {
		w.restarts = append(w.restarts, uint32(len(w.buf))) //nolint:gosec // blocks are small
	} else {
		for shared < len(k) && shared < len(w.last) && k[shared] == w.last[shared] {
			shared++
		}
	}
	w.buf = binary.AppendUvarint(w.buf, uint64(shared))        //nolint:gosec // never negative
	w.buf = binary.AppendUvarint(w.buf, uint64(len(k)-shared)) //nolint:gosec // never negative
	w.buf = binary.AppendUvarint(w.buf, uint64(len(value)))
	w.buf = append(append(w.buf, k[shared:]...), value...)
	w.last = append(w.last[:0], k...)
	w.n++
}

// Len is the number of entries, and Size that of bytes so far.
func (w *Writer) Len() int { return w.n }

// Size of the block if it was finished now.
func (w *Writer) Size() int { return len(w.buf) + 4*len(w.restarts) + 4 }

// Finish returns the block and starts a new one. The bytes are valid until
// the next Add.
func (w *Writer) Finish() []byte {
	b := w.buf
	for _, r := range w.restarts {
		b = binary.LittleEndian.AppendUint32(b, r)
	}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(w.restarts))) //nolint:gosec // blocks are small
	w.buf, w.restarts, w.last, w.n = b[:0], w.restarts[:0], w.last[:0], 0
	return b
}

// Iter goes through a block. Its values share memory with the block.
type Iter struct {
	data     []byte // the entries
	restarts []byte
	at, next int
	key      []byte
	value    []byte
	err      error
}

// NewIter reads a finished block.
func NewIter(b []byte) (*Iter, error) {
	if len(b) < 4 {
		return nil, ErrBad
	}
	n := int(binary.LittleEndian.Uint32(b[len(b)-4:]))
	if n > (len(b)-4)/4 {
		return nil, ErrBad
	}
	end := len(b) - 4 - 4*n
	return &Iter{data: b[:end], restarts: b[end : len(b)-4], at: end, next: end}, nil
}

func (it *Iter) restart(i int) int { return int(binary.LittleEndian.Uint32(it.restarts[4*i:])) }

func (it *Iter) fail() {
	it.err, it.at, it.next = ErrBad, len(it.data), len(it.data)
}

// parse reads the entry at it.next. The key before must be in it.key.
func (it *Iter) parse() {
	it.at = it.next
	if it.at >= len(it.data) {
		it.at = len(it.data)
		return
	}
	p := it.data[it.at:]
	var n [3]int
	for i := range n {
		v, size := binary.Uvarint(p)
		if size <= 0 || v > uint64(len(it.data)+len(it.key)) { //nolint:gosec // never negative
			it.fail()
			return
		}
		n[i], p = int(v), p[size:] //nolint:gosec // checked above
	}
	if n[0] > len(it.key) || n[1]+n[2] > len(p) {
		it.fail()
		return
	}
	// A new key each time: callers may hold on to the last one.
	it.key = slices.Concat(it.key[:n[0]], p[:n[1]])
	it.value = p[n[1] : n[1]+n[2] : n[1]+n[2]]
	it.next = len(it.data) - len(p) + n[1] + n[2]
	if !key.Valid(it.key) {
		it.fail()
	}
}

func (it *Iter) jump(i int) {
	it.key, it.next = nil, len(it.data)
	if len(it.restarts) > 0 {
		it.next = it.restart(i)
	}
	it.parse()
}

// Valid reports whether it stands on an entry.
func (it *Iter) Valid() bool { return it.at < len(it.data) }

// Key returns the internal key.
func (it *Iter) Key() []byte { return it.key }

// Value returns the value.
func (it *Iter) Value() []byte { return it.value }

// Err tells whether the block was bad.
func (it *Iter) Err() error { return it.err }

// First goes to the first entry.
func (it *Iter) First() { it.jump(0) }

// Next goes on by one.
func (it *Iter) Next() { it.parse() }

// near returns the last restart whose key is before k, or 0.
func (it *Iter) near(k []byte) int {
	i := sort.Search(len(it.restarts)/4, func(i int) bool {
		it.jump(i)
		return !it.Valid() || key.Compare(it.key, k) >= 0
	})
	return max(i-1, 0)
}

// SeekGE goes to the first entry that is not before k.
func (it *Iter) SeekGE(k []byte) {
	for it.jump(it.near(k)); it.Valid() && key.Compare(it.key, k) < 0; it.parse() {
	}
}

// SeekLT goes to the last entry before k.
func (it *Iter) SeekLT(k []byte) {
	it.back(it.near(k), func() bool { return key.Compare(it.key, k) < 0 })
}

// Last goes to the last entry.
func (it *Iter) Last() {
	it.back(max(len(it.restarts)/4-1, 0), func() bool { return true })
}

// back goes from a restart to the last entry for which ok holds.
func (it *Iter) back(restart int, ok func() bool) {
	it.jump(restart)
	if !it.Valid() || !ok() {
		it.at, it.next = len(it.data), len(it.data)
		return
	}
	for {
		at, next, k, value := it.at, it.next, it.key, it.value
		if it.parse(); it.err != nil {
			return
		}
		if !it.Valid() || !ok() {
			it.at, it.next, it.key, it.value = at, next, k, value
			return
		}
	}
}
