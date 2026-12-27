package table

import (
	"encoding/json"
	"errors"
	"io"

	"github.com/betulaydurmuss/stratakeep/internal/block"
	"github.com/betulaydurmuss/stratakeep/internal/bloom"
	"github.com/betulaydurmuss/stratakeep/internal/cache"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Reader reads a table. Many may use it at once. Index and filter stay in
// memory.
type Reader struct {
	f      vfs.File
	num    uint64
	cache  *cache.Cache
	size   int64
	filter []byte
	index  []byte
	props  Props
}

// Open reads the end of a table. The reader closes the file, also if there
// is an error.
func Open(f vfs.File, num uint64, c *cache.Cache) (*Reader, error) {
	r := &Reader{f: f, num: num, cache: c}
	if err := r.load(); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return r, nil
}

func (r *Reader) load() error {
	filter, index, props, size, err := readFooter(r.f)
	if err != nil {
		return err
	}
	r.size = size
	if r.filter, err = r.read(filter); err != nil {
		return err
	}
	if r.index, err = r.read(index); err != nil {
		return err
	}
	b, err := r.read(props)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &r.props); err != nil {
		return corrupt("properties: %v", err)
	}
	if _, err := block.NewIter(r.index); err != nil {
		return corrupt("index: %v", err)
	}
	return nil
}

// Close closes the file.
func (r *Reader) Close() error { return r.f.Close() }

// Props says what is in the table.
func (r *Reader) Props() Props { return r.props }

// Size of the file.
func (r *Reader) Size() int64 { return r.size }

// FilterBytes is the size of the filter.
func (r *Reader) FilterBytes() int { return len(r.filter) }

func (r *Reader) read(h Handle) ([]byte, error) {
	n := int64(h.Size) + trailSize
	if h.Offset > uint64(r.size) || int64(h.Offset)+n > r.size { //nolint:gosec // not negative, and checked
		return nil, corrupt("a block outside the file")
	}
	b := make([]byte, n)
	if got, err := r.f.ReadAt(b, int64(h.Offset)); err != nil && (!errors.Is(err, io.EOF) || int64(got) < n) { //nolint:gosec // checked
		return nil, err
	}
	return open(b)
}

// Probe tells what a lookup did.
type Probe struct {
	// Filtered is set if the filter said that the key is not there.
	Filtered bool `json:"filtered"`
	// Blocks were looked into, of which Cached did not come from the file.
	Blocks int `json:"blocks"`
	Cached int `json:"cached"`
}

// block returns the block at h. With keep it goes through the cache.
func (r *Reader) block(h Handle, keep bool, p *Probe) ([]byte, error) {
	k := cache.Key{File: r.num, Offset: h.Offset}
	if p != nil {
		p.Blocks++
	}
	if keep {
		if b, ok := r.cache.Get(k); ok {
			if p != nil {
				p.Cached++
			}
			return b, nil
		}
	}
	b, err := r.read(h)
	if err == nil && keep {
		r.cache.Put(k, b)
	}
	return b, err
}

// MayHave asks the filter for the hash of a key.
func (r *Reader) MayHave(hash uint64) bool { return bloom.Has(r.filter, hash) }

// Get returns the first entry that is not before k and has the same key of
// the user, or a nil key. The hash is that of the key of the user.
func (r *Reader) Get(k []byte, hash uint64, p *Probe) (found, value []byte, err error) {
	if !r.MayHave(hash) {
		p.Filtered = true
		return nil, nil, nil
	}
	index, err := block.NewIter(r.index)
	if err != nil {
		return nil, nil, corrupt("index: %v", err)
	}
	// No entry of the key can be behind this block: the index would have
	// the key itself in between.
	if index.SeekGE(k); !index.Valid() {
		return nil, nil, index.Err()
	}
	it, err := r.open(index, true, p)
	if err != nil {
		return nil, nil, err
	}
	if it.SeekGE(k); !it.Valid() || string(key.User(it.Key())) != string(key.User(k)) {
		return nil, nil, it.Err()
	}
	return it.Key(), it.Value(), nil
}

// open returns the block that the index stands on.
func (r *Reader) open(index *block.Iter, keep bool, p *Probe) (*block.Iter, error) {
	if len(index.Value()) != 12 {
		return nil, corrupt("index")
	}
	b, err := r.block(handle(index.Value()), keep, p)
	if err != nil {
		return nil, err
	}
	it, err := block.NewIter(b)
	if err != nil {
		return nil, corrupt("%v", err)
	}
	return it, nil
}
