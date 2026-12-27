package stratakeep

import (
	"math/rand/v2"
	"path/filepath"
	"testing"
)

func TestBackup(t *testing.T) {
	dir := t.TempDir()
	opt := tiny(Leveled)
	opt.NoSync = true
	db, err := Open(filepath.Join(dir, "a"), opt)
	ok(t, err)
	r, m := rand.New(rand.NewPCG(1, 1)), model{}
	for range 120 {
		m.step(t, db, r, 100)
	}
	ok(t, db.Backup(filepath.Join(dir, "b")))
	then := m.copy()
	for range 120 {
		m.step(t, db, r, 100)
	}
	if db.Backup(filepath.Join(dir, "b")) == nil {
		t.Error("wrote over a backup")
	}
	ok(t, db.Compact())
	m.same(t, db, 100)
	ok(t, db.Close())
	for range 2 {
		b, err := Open(filepath.Join(dir, "b"), opt)
		ok(t, err)
		then.same(t, b, 100)
		then.step(t, b, r, 100)
		then.same(t, b, 100)
		ok(t, b.Close())
	}
}
