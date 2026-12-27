package table

import "github.com/betulaydurmuss/stratakeep/internal/block"

// Iter goes through a table. After SeekLT and Last it has to be sent
// somewhere else before Next.
type Iter struct {
	r     *Reader
	keep  bool
	index *block.Iter
	block *block.Iter
	err   error
	// skip is told about bad blocks, which are left out then.
	skip func(error)
}

// Good returns an iterator that leaves out blocks that cannot be read, and
// tells skip about each. It is there to save what can be saved.
func (r *Reader) Good(skip func(error)) *Iter {
	it := r.Iter(false)
	it.skip = skip
	return it
}

// nothing is a block without entries.
var nothing = []byte{0, 0, 0, 0}

// Iter returns an iterator that stands nowhere yet. With keep, blocks go
// through the cache; a merge that reads a table once leaves it alone, and
// reads ahead instead.
func (r *Reader) Iter(keep bool) *Iter {
	if !keep {
		own := *r
		own.f = &ahead{File: r.f}
		r = &own
	}
	it := &Iter{r: r, keep: keep}
	it.index, it.err = block.NewIter(r.index)
	return it
}

// Valid reports whether it stands on an entry.
func (it *Iter) Valid() bool { return it.err == nil && it.block != nil && it.block.Valid() }

// Key returns the internal key.
func (it *Iter) Key() []byte { return it.block.Key() }

// Value returns the value.
func (it *Iter) Value() []byte { return it.block.Value() }

// Err tells why it stopped if it was not the end.
func (it *Iter) Err() error { return it.err }

// enter opens the block that the index stands on.
func (it *Iter) enter() bool {
	it.block = nil
	if it.err != nil {
		return false
	}
	if !it.index.Valid() {
		it.err = it.index.Err()
		return false
	}
	it.block, it.err = it.r.open(it.index, it.keep, nil)
	it.pass()
	return it.err == nil
}

// pass goes over a bad block if that is wanted.
func (it *Iter) pass() {
	if it.err != nil && it.skip != nil {
		it.skip(it.err)
		it.block, it.err = block.NewIter(nothing)
	}
}

// forward goes to the next block if this one has no more.
func (it *Iter) forward() {
	for it.err == nil && it.block != nil && !it.block.Valid() {
		if it.err = it.block.Err(); it.err != nil {
			it.err = corrupt("%v", it.err)
			if it.pass(); it.err != nil {
				return
			}
		}
		it.index.Next()
		if it.enter() {
			it.block.First()
		}
	}
}

// First goes to the first entry.
func (it *Iter) First() {
	if it.err != nil {
		return
	}
	it.index.First()
	if it.enter() {
		it.block.First()
		it.forward()
	}
}

// Next goes on by one.
func (it *Iter) Next() {
	it.block.Next()
	it.forward()
}

// SeekGE goes to the first entry that is not before k.
func (it *Iter) SeekGE(k []byte) {
	if it.err != nil {
		return
	}
	it.index.SeekGE(k)
	if it.enter() {
		it.block.SeekGE(k)
		it.forward()
	}
}

// Last goes to the last entry.
func (it *Iter) Last() {
	if it.err != nil {
		return
	}
	it.index.Last()
	if it.enter() {
		it.block.Last()
	}
}

// SeekLT goes to the last entry before k.
func (it *Iter) SeekLT(k []byte) {
	if it.err != nil {
		return
	}
	it.index.SeekGE(k)
	if !it.index.Valid() {
		it.Last()
		return
	}
	at := string(it.index.Key())
	if it.enter() {
		it.block.SeekLT(k)
	}
	if it.err != nil || it.block.Valid() {
		return
	}
	// All of the block is at k or behind it.
	it.index.SeekLT([]byte(at))
	if it.enter() {
		it.block.Last()
	}
}
