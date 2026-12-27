package merge

import (
	"bytes"
	"sort"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

// Link is one of the sources of a Chain with its first and last key.
type Link struct {
	Min, Max []byte
	Open     func() (Iter, error)
}

// Chain goes through sources that follow each other and share no key. It
// opens one at a time.
type Chain struct {
	links []Link
	at    int
	it    Iter
	err   error
}

// NewChain links sources that are in order.
func NewChain(links []Link) *Chain { return &Chain{links: links, at: -1} }

// enter opens a link, or leaves the chain if there is no such.
func (c *Chain) enter(i int) bool {
	if c.err != nil || i < 0 || i >= len(c.links) {
		c.it, c.at = nil, -1
		return false
	}
	if i != c.at {
		c.at = i
		c.it, c.err = c.links[i].Open()
		if c.err != nil {
			c.it = nil
			return false
		}
	}
	return true
}

// forward goes on to the next link where this one has no more.
func (c *Chain) forward() {
	for c.it != nil && !c.it.Valid() {
		if c.err = c.it.Err(); c.err != nil {
			c.it = nil
			return
		}
		if c.enter(c.at + 1) {
			c.it.First()
		}
	}
}

// First goes to the first entry.
func (c *Chain) First() {
	if c.enter(0) {
		c.it.First()
		c.forward()
	}
}

// Next goes on by one.
func (c *Chain) Next() {
	c.it.Next()
	c.forward()
}

// SeekGE goes to the first entry that is not before k.
func (c *Chain) SeekGE(k []byte) {
	u := key.User(k)
	if c.enter(sort.Search(len(c.links), func(i int) bool { return bytes.Compare(c.links[i].Max, u) >= 0 })) {
		c.it.SeekGE(k)
		c.forward()
	}
}

// backward goes to the end of the link before where this one has nothing.
func (c *Chain) backward() {
	for c.it != nil && !c.it.Valid() {
		if c.err = c.it.Err(); c.err != nil {
			c.it = nil
			return
		}
		if c.enter(c.at - 1) {
			c.it.Last()
		}
	}
}

// Last goes to the last entry.
func (c *Chain) Last() {
	if c.enter(len(c.links) - 1) {
		c.it.Last()
		c.backward()
	}
}

// SeekLT goes to the last entry before k.
func (c *Chain) SeekLT(k []byte) {
	u := key.User(k)
	if c.enter(sort.Search(len(c.links), func(i int) bool { return bytes.Compare(c.links[i].Min, u) > 0 }) - 1) {
		c.it.SeekLT(k)
		c.backward()
	}
}

// Valid reports whether it stands on an entry.
func (c *Chain) Valid() bool { return c.it != nil && c.it.Valid() }

// Key returns the internal key.
func (c *Chain) Key() []byte { return c.it.Key() }

// Value returns the value.
func (c *Chain) Value() []byte { return c.it.Value() }

// Err tells why it stopped if it was not the end.
func (c *Chain) Err() error { return c.err }
