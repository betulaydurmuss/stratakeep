// Package skip is a sorted list in memory. One writer may add to it while
// any number of readers go through it without waiting.
package skip

import (
	"math/bits"
	"math/rand/v2"
	"sync/atomic"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

const height = 14

type node struct {
	key, value []byte
	next       []atomic.Pointer[node]
}

// List holds internal keys and their values.
type List struct {
	head *node
	size atomic.Int64
	n    atomic.Int64
}

// New returns an empty list.
func New() *List { return &List{head: &node{next: make([]atomic.Pointer[node], height)}} }

// overhead is about what a node takes besides its key and value.
const overhead = 80

// Size is about the memory that the list takes.
func (l *List) Size() int64 { return l.size.Load() }

// Len is the number of entries.
func (l *List) Len() int { return int(l.n.Load()) }

// before returns the last node that is before k, and the one that followed
// it. A caller must not read the second from the first: a node that was
// added since would be before k as well. If prev is not nil it gets the last
// one of every layer.
func (l *List) before(k []byte, prev *[height]*node) (n, next *node) {
	n = l.head
	for i := height - 1; i >= 0; i-- {
		for {
			next = n.next[i].Load()
			if next == nil || key.Compare(next.key, k) >= 0 {
				break
			}
			n = next
		}
		if prev != nil {
			prev[i] = n
		}
	}
	return n, next
}

// Add puts an entry into the list. The key must not be there yet, and the
// list keeps both slices.
func (l *List) Add(k, value []byte) {
	var prev [height]*node
	l.before(k, &prev)
	// Every layer has a quarter of the nodes of the one below.
	h := min(1+bits.TrailingZeros64(rand.Uint64()|1<<62)/2, height) //nolint:gosec // only spreads the heights
	n := &node{key: k, value: value, next: make([]atomic.Pointer[node], h)}
	for i := range h {
		n.next[i].Store(prev[i].next[i].Load())
	}
	// From the bottom up: a reader that finds the node finds what follows.
	for i := range h {
		prev[i].next[i].Store(n) //nolint:gosec // both reach up to h
	}
	l.size.Add(int64(len(k) + len(value) + overhead))
	l.n.Add(1)
}

// Iter goes through a list.
type Iter struct {
	l *List
	n *node
}

// Iter returns an iterator that stands nowhere yet.
func (l *List) Iter() *Iter { return &Iter{l: l} }

// Valid reports whether it stands on an entry.
func (it *Iter) Valid() bool { return it.n != nil && it.n != it.l.head }

// Key returns the internal key.
func (it *Iter) Key() []byte { return it.n.key }

// Value returns the value.
func (it *Iter) Value() []byte { return it.n.value }

// Err returns nil: memory does not fail.
func (it *Iter) Err() error { return nil }

// First goes to the first entry.
func (it *Iter) First() { it.n = it.l.head.next[0].Load() }

// Next goes on by one.
func (it *Iter) Next() { it.n = it.n.next[0].Load() }

// SeekGE goes to the first entry that is not before k.
func (it *Iter) SeekGE(k []byte) { _, it.n = it.l.before(k, nil) }

// SeekLT goes to the last entry before k.
func (it *Iter) SeekLT(k []byte) { it.n, _ = it.l.before(k, nil) }

// Last goes to the last entry.
func (it *Iter) Last() {
	n := it.l.head
	for i := height - 1; i >= 0; i-- {
		for next := n.next[i].Load(); next != nil; next = n.next[i].Load() {
			n = next
		}
	}
	it.n = n
}
