// Package cache keeps the blocks that were used last.
package cache

import (
	"container/list"
	"sync"
	"sync/atomic"
)

// Key names a block: the number of its file, and where it starts.
type Key struct {
	File, Offset uint64
}

const shards = 16

type shard struct {
	mu     sync.Mutex
	blocks map[Key]*list.Element
	// used has the last one in front.
	used list.List
	size int64
}

type entry struct {
	key  Key
	data []byte
}

// Cache holds blocks up to a number of bytes. A nil one holds nothing.
type Cache struct {
	shards       [shards]shard
	limit        int64
	hits, misses atomic.Uint64
}

// New returns a cache for size bytes, or nil.
func New(size int64) *Cache {
	if size <= 0 {
		return nil
	}
	c := &Cache{limit: max(size/shards, 1)}
	for i := range c.shards {
		c.shards[i].blocks = map[Key]*list.Element{}
	}
	return c
}

func (c *Cache) shard(k Key) *shard {
	h := (k.File*31 + k.Offset) * 0x9e3779b97f4a7c15
	return &c.shards[h>>60]
}

// Get returns a block that must not be changed.
func (c *Cache) Get(k Key) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	s := c.shard(k)
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.blocks[k]
	if !ok {
		c.misses.Add(1)
		return nil, false
	}
	c.hits.Add(1)
	s.used.MoveToFront(e)
	return e.Value.(*entry).data, true
}

func (s *shard) drop(e *list.Element) {
	old := s.used.Remove(e).(*entry)
	delete(s.blocks, old.key)
	s.size -= int64(len(old.data))
}

// Put adds a block, and drops others that were not used for long.
func (c *Cache) Put(k Key, data []byte) {
	if c == nil || int64(len(data)) > c.limit {
		return
	}
	s := c.shard(k)
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.blocks[k]; ok {
		s.drop(e)
	}
	s.blocks[k] = s.used.PushFront(&entry{k, data})
	s.size += int64(len(data))
	for s.size > c.limit {
		s.drop(s.used.Back())
	}
}

// Forget drops the blocks of a file that is gone.
func (c *Cache) Forget(file uint64) {
	if c == nil {
		return
	}
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		for k, e := range s.blocks {
			if k.File == file {
				s.drop(e)
			}
		}
		s.mu.Unlock()
	}
}

// Stats of a cache.
type Stats struct {
	Hits   uint64 `json:"hits"`
	Misses uint64 `json:"misses"`
	Bytes  int64  `json:"bytes"`
	Blocks int    `json:"blocks"`
	Limit  int64  `json:"limit"`
}

// Stats counts.
func (c *Cache) Stats() Stats {
	if c == nil {
		return Stats{}
	}
	st := Stats{Hits: c.hits.Load(), Misses: c.misses.Load(), Limit: c.limit * shards}
	for i := range c.shards {
		s := &c.shards[i]
		s.mu.Lock()
		st.Bytes += s.size
		st.Blocks += len(s.blocks)
		s.mu.Unlock()
	}
	return st
}
