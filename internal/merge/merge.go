// Package merge reads many sorted sources as if they were one.
package merge

import "github.com/betulaydurmuss/stratakeep/internal/key"

// Iter goes through internal keys in order. After SeekLT and Last only the
// entry itself may be read; Next needs one of the others first.
type Iter interface {
	First()
	Next()
	SeekGE(k []byte)
	SeekLT(k []byte)
	Last()
	Valid() bool
	Key() []byte
	Value() []byte
	Err() error
}

// All goes through several iterators at once.
type All struct {
	list []Iter
	// heap holds those with entries, the one with the smallest key in front.
	heap []Iter
	err  error
}

// New merges iterators.
func New(list ...Iter) *All { return &All{list: list} }

// down moves the entry at i to where it belongs.
func (a *All) down(i int) {
	h := a.heap
	for {
		c := 2*i + 1
		if c >= len(h) {
			return
		}
		if c+1 < len(h) && key.Compare(h[c+1].Key(), h[c].Key()) < 0 {
			c++
		}
		if key.Compare(h[i].Key(), h[c].Key()) <= 0 {
			return
		}
		h[i], h[c] = h[c], h[i]
		i = c
	}
}

func (a *All) start(seek func(Iter)) {
	a.heap = a.heap[:0]
	for _, it := range a.list {
		seek(it)
		if err := it.Err(); err != nil {
			a.fail(err)
			return
		}
		if it.Valid() {
			a.heap = append(a.heap, it)
		}
	}
	for i := len(a.heap)/2 - 1; i >= 0; i-- {
		a.down(i)
	}
}

func (a *All) fail(err error) { a.err, a.heap = err, nil }

// First goes to the first entry.
func (a *All) First() { a.start(func(it Iter) { it.First() }) }

// SeekGE goes to the first entry that is not before k.
func (a *All) SeekGE(k []byte) { a.start(func(it Iter) { it.SeekGE(k) }) }

// Next goes on by one.
func (a *All) Next() {
	it := a.heap[0]
	it.Next()
	if err := it.Err(); err != nil {
		a.fail(err)
		return
	}
	if !it.Valid() {
		n := len(a.heap) - 1
		a.heap[0] = a.heap[n]
		a.heap = a.heap[:n]
	}
	a.down(0)
}

// back sends all of them backwards and keeps the one that is the last.
func (a *All) back(seek func(Iter)) {
	a.start(seek)
	if len(a.heap) == 0 {
		return
	}
	last := a.heap[0]
	for _, it := range a.heap[1:] {
		if key.Compare(it.Key(), last.Key()) > 0 {
			last = it
		}
	}
	a.heap = append(a.heap[:0], last)
}

// Last goes to the last entry.
func (a *All) Last() { a.back(func(it Iter) { it.Last() }) }

// SeekLT goes to the last entry before k.
func (a *All) SeekLT(k []byte) { a.back(func(it Iter) { it.SeekLT(k) }) }

// Valid reports whether it stands on an entry.
func (a *All) Valid() bool { return len(a.heap) > 0 }

// Key returns the internal key.
func (a *All) Key() []byte { return a.heap[0].Key() }

// Value returns the value.
func (a *All) Value() []byte { return a.heap[0].Value() }

// Err tells why it stopped if it was not the end.
func (a *All) Err() error { return a.err }
