package stratakeep

import (
	"bytes"
	"errors"

	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/merge"
)

func sameUser(a, b []byte) bool { return bytes.Equal(key.User(a), key.User(b)) }

// Iter goes through the keys as they were when it was made. It has to be
// closed, and only one goroutine may use it.
type Iter struct {
	v            view
	it           *merge.All
	lower, upper []byte
	key, value   []byte
	valid        bool
	err          error
	closed       bool
}

// Iter returns an iterator over the keys from lower up to, but without,
// upper. Nil stands for no limit. It stands nowhere yet.
func (db *DB) Iter(lower, upper []byte) (*Iter, error) { return db.iter(lower, upper, nil) }

func (db *DB) iter(lower, upper []byte, snap *Snapshot) (*Iter, error) {
	v, err := db.view(snap)
	if err != nil {
		return nil, err
	}
	var list []merge.Iter
	for _, l := range v.lists {
		list = append(list, l.Iter())
	}
	for _, runs := range v.version.Levels {
		for _, r := range runs {
			list = append(list, db.chain(r.Files, true))
		}
	}
	return &Iter{v: v, it: merge.New(list...), lower: bytes.Clone(lower), upper: bytes.Clone(upper)}, nil
}

// Close lets go of the tables. It returns the error that stopped the
// iterator, if one did.
func (i *Iter) Close() error {
	if !i.closed {
		i.closed, i.valid = true, false
		i.v.release()
	}
	return i.err
}

// Valid reports whether it stands on a key.
func (i *Iter) Valid() bool { return i.valid }

// Key returns the key. It must not be changed.
func (i *Iter) Key() []byte { return i.key }

// Value returns the value. It must not be changed.
func (i *Iter) Value() []byte { return i.value }

// Err tells why it stopped if it was not the end.
func (i *Iter) Err() error { return i.err }

func (i *Iter) usable() bool {
	i.valid = false
	if i.closed && i.err == nil {
		i.err = ErrClosed
	}
	return i.err == nil
}

// check notes an error of the tables.
func (i *Iter) check() bool {
	if err := i.it.Err(); err != nil {
		i.err = err
	}
	return i.err == nil
}

// settle goes on to the first version that can be seen, starting where the
// merged iterator stands. Versions of the key passed are left out.
func (i *Iter) settle(passed []byte, some bool) {
	for ; i.it.Valid(); i.it.Next() {
		k := i.it.Key()
		user := key.User(k)
		if i.upper != nil && bytes.Compare(user, i.upper) >= 0 {
			return
		}
		if key.Seq(k) > i.v.seq || some && bytes.Equal(user, passed) {
			continue
		}
		if key.KindOf(k) == key.Delete {
			passed, some = user, true
			continue
		}
		i.key, i.value, i.valid = user, i.it.Value(), true
		return
	}
	i.check()
}

// First goes to the first key.
func (i *Iter) First() { i.Seek(i.lower) }

// Seek goes to the first key that is not before k.
func (i *Iter) Seek(k []byte) {
	if !i.usable() {
		return
	}
	if bytes.Compare(k, i.lower) < 0 {
		k = i.lower
	}
	i.it.SeekGE(key.Make(k, i.v.seq, key.Set))
	i.settle(nil, false)
}

// Next goes on by one.
func (i *Iter) Next() {
	if !i.valid || !i.usable() {
		return
	}
	i.settle(i.key, true)
}

// Last goes to the last key.
func (i *Iter) Last() {
	if !i.usable() {
		return
	}
	if i.upper == nil {
		i.it.Last()
	} else {
		i.it.SeekLT(key.Make(i.upper, key.MaxSeq, key.Set))
	}
	i.back()
}

// Prev goes back by one. It costs two searches where Next costs none.
func (i *Iter) Prev() {
	if !i.valid || !i.usable() {
		return
	}
	i.it.SeekLT(key.Make(i.key, key.MaxSeq, key.Set))
	i.back()
}

// back finds the version to show of the key that the merged iterator stands
// on, or of the one before if there is none.
func (i *Iter) back() {
	for i.check() && i.it.Valid() {
		user := key.User(i.it.Key())
		if bytes.Compare(user, i.lower) < 0 {
			return
		}
		i.it.SeekGE(key.Make(user, i.v.seq, key.Set))
		if !i.check() {
			return
		}
		if i.it.Valid() && bytes.Equal(key.User(i.it.Key()), user) && key.KindOf(i.it.Key()) == key.Set {
			i.key, i.value, i.valid = user, i.it.Value(), true
			return
		}
		i.it.SeekLT(key.Make(user, key.MaxSeq, key.Set))
	}
}

// ErrStop can be returned by the function that Scan calls to end the scan.
var ErrStop = errors.New("stop")

// Scan calls f with every key from lower up to, but without, upper.
func (db *DB) Scan(lower, upper []byte, f func(k, value []byte) error) error {
	return scan(db, lower, upper, nil, f)
}

func scan(db *DB, lower, upper []byte, snap *Snapshot, f func(k, value []byte) error) error {
	it, err := db.iter(lower, upper, snap)
	if err != nil {
		return err
	}
	for it.First(); it.Valid(); it.Next() {
		if err := f(it.Key(), it.Value()); err != nil {
			_ = it.Close()
			if errors.Is(err, ErrStop) {
				return nil
			}
			return err
		}
	}
	return it.Close()
}

// Prefix returns the limits for all keys that start with p.
func Prefix(p []byte) (lower, upper []byte) {
	upper = bytes.Clone(p)
	for len(upper) > 0 && upper[len(upper)-1] == 0xff {
		upper = upper[:len(upper)-1]
	}
	if len(upper) == 0 {
		return p, nil
	}
	upper[len(upper)-1]++
	return p, upper
}
