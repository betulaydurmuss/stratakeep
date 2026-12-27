package stratakeep

// Snapshot shows the store as it was when the snapshot was taken. As long as
// it is open the old versions stay on the disk.
type Snapshot struct {
	db  *DB
	seq uint64
}

// Snapshot takes one. It has to be closed.
func (db *DB) Snapshot() (*Snapshot, error) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if db.closed {
		return nil, ErrClosed
	}
	s := &Snapshot{db, db.seq.Load()}
	db.snapshots[s] = struct{}{}
	return s, nil
}

// Get returns the value that a key had, or ErrNotFound.
func (s *Snapshot) Get(k []byte) ([]byte, error) { return s.db.get(k, s) }

// Iter is like that of the store.
func (s *Snapshot) Iter(lower, upper []byte) (*Iter, error) { return s.db.iter(lower, upper, s) }

// Scan is like that of the store.
func (s *Snapshot) Scan(lower, upper []byte, f func(k, value []byte) error) error {
	return scan(s.db, lower, upper, s, f)
}

// Seq is the number of the last write that the snapshot sees.
func (s *Snapshot) Seq() uint64 { return s.seq }

// Close lets the old versions go.
func (s *Snapshot) Close() {
	s.db.mu.Lock()
	defer s.db.mu.Unlock()
	delete(s.db.snapshots, s)
}
