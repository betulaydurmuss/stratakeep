package stratakeep

import (
	"errors"
	"strconv"
	"sync"
	"testing"
)

func TestUpdate(t *testing.T) {
	db := memory(t, nil)
	ok(t, db.Put([]byte("a"), []byte("1")))
	broken := errors.New("broken")
	err := db.Update(func(tx *Tx) error {
		tx.Put([]byte("a"), []byte("2"))
		return broken
	})
	if !errors.Is(err, broken) {
		t.Error(err)
	}
	want(t, db.Get, "a", "1")
	ok(t, db.Update(func(tx *Tx) error {
		want(t, tx.Get, "a", "1")
		tx.Put([]byte("a"), []byte("2"))
		want(t, tx.Get, "a", "2")
		tx.Delete([]byte("a"))
		gone(t, tx.Get, "a")
		tx.Put([]byte("b"), []byte("3"))
		gone(t, db.Get, "b")
		return nil
	}))
	gone(t, db.Get, "a")
	want(t, db.Get, "b", "3")
	ok(t, db.Update(func(tx *Tx) error { _, err := tx.Get([]byte("b")); return err }))
}

func TestConflict(t *testing.T) {
	db := memory(t, nil)
	ok(t, db.Put([]byte("a"), []byte("1")))
	n := 0
	ok(t, db.Update(func(tx *Tx) error {
		v, err := tx.Get([]byte("a"))
		if n++; n == 1 {
			// Somebody else takes the key away, and a merge every trace of it.
			ok(t, db.Delete([]byte("a")))
			ok(t, db.Compact())
		}
		tx.Put([]byte("saw"), v)
		if n == 2 && !errors.Is(err, ErrNotFound) {
			t.Error("still there", err)
		}
		return nil
	}))
	if want(t, db.Get, "saw", ""); n != 2 {
		t.Error("ran", n, "times")
	}
	err := db.Update(func(tx *Tx) error {
		_, _ = tx.Get([]byte("a"))
		ok(t, db.Put([]byte("a"), nil))
		tx.Put([]byte("b"), nil)
		return nil
	})
	if !errors.Is(err, ErrConflict) {
		t.Error(err)
	}
}

// TestTogether lets goroutines count up and move amounts at the same time.
func TestTogether(t *testing.T) {
	db := memory(t, tiny(Leveled))
	add := func(k string, n int) error {
		return db.Update(func(tx *Tx) error {
			v, err := tx.Get([]byte(k))
			if err != nil && !errors.Is(err, ErrNotFound) {
				return err
			}
			old, _ := strconv.Atoi(string(v))
			tx.Put([]byte(k), []byte(strconv.Itoa(old+n)))
			return nil
		})
	}
	var wg sync.WaitGroup
	for g := range 6 {
		wg.Go(func() {
			for i := range 200 {
				for errors.Is(add(name(i%3), 1), ErrConflict) {
				}
				var b Batch
				b.Put([]byte("left"), []byte(strconv.Itoa(1000*g+i)))
				b.Put([]byte("right"), []byte(strconv.Itoa(1000*g+i)))
				if err := db.Write(&b); err != nil {
					t.Error(err)
				}
				s, err := db.Snapshot()
				if err != nil {
					t.Error(err)
					return
				}
				l, _ := s.Get([]byte("left"))
				r, _ := s.Get([]byte("right"))
				if string(l) != string(r) {
					t.Errorf("saw half of a batch: %s %s", l, r)
				}
				s.Close()
			}
		})
	}
	wg.Wait()
	sum := 0
	for i := range 3 {
		v, err := db.Get([]byte(name(i)))
		ok(t, err)
		n, _ := strconv.Atoi(string(v))
		sum += n
	}
	if sum != 1200 {
		t.Error("counted", sum)
	}
}
