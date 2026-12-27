package cache

import (
	"sync"
	"testing"
)

func TestCache(t *testing.T) {
	c := New(16 * 100)
	block := make([]byte, 40)
	hot := Key{1, 0}
	c.Put(hot, block)
	for i := range uint64(1000) {
		c.Put(Key{2, i * 4096}, block)
		if _, ok := c.Get(hot); !ok {
			t.Fatal("dropped a block that is used all the time, after", i)
		}
	}
	st := c.Stats()
	if st.Bytes > st.Limit || st.Bytes != int64(st.Blocks)*40 || st.Blocks < 16 || st.Hits != 1000 {
		t.Errorf("%+v", st)
	}
	c.Put(hot, make([]byte, 10))
	if b, _ := c.Get(hot); len(b) != 10 {
		t.Error("kept the old one")
	}
	c.Put(Key{3, 0}, make([]byte, 101))
	if _, ok := c.Get(Key{3, 0}); ok {
		t.Error("took a block larger than its share")
	}
	c.Forget(2)
	if st := c.Stats(); st.Blocks != 1 || st.Bytes != 10 || st.Misses != 1 {
		t.Errorf("%+v", st)
	}
}

func TestNoCache(t *testing.T) {
	c := New(0)
	c.Put(Key{1, 1}, []byte("x"))
	c.Forget(1)
	if _, ok := c.Get(Key{1, 1}); ok || c.Stats() != (Stats{}) {
		t.Error("kept something")
	}
}

func TestTogether(t *testing.T) {
	c := New(16 * 200)
	var wg sync.WaitGroup
	for g := range uint64(4) {
		wg.Go(func() {
			for i := range uint64(5000) {
				k := Key{i % 5, i % 97}
				if b, ok := c.Get(k); ok && b[0] != byte(k.Offset) {
					t.Error("another block")
				}
				c.Put(k, []byte{byte(k.Offset), byte(g)})
				if i%500 == 0 {
					c.Forget(g)
				}
			}
		})
	}
	wg.Wait()
}
