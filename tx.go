package stratakeep

import (
	"errors"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

// ErrConflict is returned by Update if others kept changing what it read.
var ErrConflict = errors.New("others changed what the update had read")

// Tx reads a snapshot and collects writes.
type Tx struct {
	snap   *Snapshot
	batch  Batch
	writes map[string]*[]byte // nil for a deletion
	reads  map[string]struct{}
}

// Get returns the value of a key, or ErrNotFound. It sees the writes of the
// same Tx.
func (tx *Tx) Get(k []byte) ([]byte, error) {
	if v, ok := tx.writes[string(k)]; ok {
		if v == nil {
			return nil, ErrNotFound
		}
		return append([]byte{}, *v...), nil
	}
	tx.reads[string(k)] = struct{}{}
	return tx.snap.Get(k)
}

// Put sets a key when the Tx is done.
func (tx *Tx) Put(k, value []byte) {
	tx.batch.Put(k, value)
	v := append([]byte{}, value...)
	tx.writes[string(k)] = &v
}

// Delete removes a key when the Tx is done.
func (tx *Tx) Delete(k []byte) {
	tx.batch.Delete(k)
	tx.writes[string(k)] = nil
}

const maxTries = 100

// Update lets f read and write as if nobody else did. Nothing is locked: if
// something that f read was changed in the meantime, f runs again. If f
// returns an error nothing is written.
func (db *DB) Update(f func(tx *Tx) error) error {
	for range maxTries {
		if err := db.try(f); !errors.Is(err, ErrConflict) {
			return err
		}
	}
	return ErrConflict
}

func (db *DB) try(f func(tx *Tx) error) error {
	snap, err := db.Snapshot()
	if err != nil {
		return err
	}
	defer snap.Close()
	tx := &Tx{snap: snap, writes: map[string]*[]byte{}, reads: map[string]struct{}{}}
	if err := f(tx); err != nil {
		return err
	}
	if tx.batch.err == nil && tx.batch.n == 0 {
		return nil
	}
	return db.write(&tx.batch, !db.opt.NoSync, tx.check)
}

// check runs when it is the turn of this write, so nobody else writes.
func (tx *Tx) check() error {
	v, err := tx.snap.db.view(nil)
	if err != nil {
		return err
	}
	defer v.release()
	for k := range tx.reads {
		found, _, err := v.find([]byte(k), nil)
		if err != nil {
			return err
		}
		if found != nil && key.Seq(found) > tx.snap.seq {
			return ErrConflict
		}
	}
	return nil
}
