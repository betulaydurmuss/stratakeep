package salvage

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

const keys = 400

// store has every third key deleted, and the last ones only in the log.
func store(t *testing.T) *vfs.Mem {
	t.Helper()
	sys := vfs.NewMem()
	db, err := stratakeep.OpenOn(sys, "d", &stratakeep.Options{MemtableBytes: 1 << 20, TableBytes: 4000, BlockBytes: 500, Runs: 9})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"old", "new"} {
		for i := range keys {
			if err := db.Put(fmt.Appendf(nil, "k%03d", i), fmt.Append(nil, value, i)); err != nil {
				t.Fatal(err)
			}
			if i == keys-20 && value == "new" {
				for i := 0; i < keys; i += 3 {
					_ = db.Delete(fmt.Appendf(nil, "k%03d", i))
				}
				_ = db.Flush()
			}
		}
		if value == "old" {
			_ = db.Flush()
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return sys
}

func repair(t *testing.T, sys *vfs.Mem) (*Report, map[string]string) {
	t.Helper()
	r, err := Run(sys, "d", "new", nil)
	if err != nil {
		t.Fatal(err)
	}
	db, err := stratakeep.OpenOn(sys, "new", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := map[string]string{}
	if err := db.Scan(nil, nil, func(k, v []byte) error { m[string(k)] = string(v); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(m) != r.Keys {
		t.Errorf("%d keys, the report says %d", len(m), r.Keys)
	}
	return r, m
}

// compare returns how many keys are missing. No other may have changed.
func compare(t *testing.T, m map[string]string, deleted bool) (lost int) {
	t.Helper()
	for i := range keys {
		k := fmt.Sprintf("k%03d", i)
		v, there := m[k]
		switch {
		case i%3 == 0 && i <= keys-20:
			if there && !deleted {
				t.Error(k, "is back as", v)
			}
		case !there:
			lost++
		case v != fmt.Sprint("new", i) && !deleted:
			t.Error(k, "is", v)
		}
	}
	return lost
}

func tables(sys *vfs.Mem) []string {
	names, _ := sys.List("d")
	var list []string
	for _, n := range names {
		if strings.HasSuffix(n, ".sst") {
			list = append(list, "d/"+n)
		}
	}
	return list
}

func TestNothingLost(t *testing.T) {
	sys := store(t)
	r, m := repair(t, sys)
	if len(r.Losses) != 0 || r.Guessed || r.Tables != len(tables(sys)) || r.Logs != 1 || compare(t, m, false) != 0 {
		t.Errorf("%+v", r)
	}
	if _, err := Run(sys, "d", "new", nil); err == nil {
		t.Error("wrote into a store")
	}
}

func TestWithoutManifest(t *testing.T) {
	sys := store(t)
	if err := sys.Remove("d/CURRENT"); err != nil {
		t.Fatal(err)
	}
	r, m := repair(t, sys)
	if !r.Guessed || compare(t, m, false) != 0 {
		t.Errorf("%+v", r)
	}
}

func TestDamaged(t *testing.T) {
	sys := store(t)
	list := tables(sys)
	last := list[len(list)-1]
	if err := errors.Join(sys.Damage(list[0], 10), sys.Damage(last, 10), sys.Remove(list[1])); err != nil {
		t.Fatal(err)
	}
	r, m := repair(t, sys)
	if len(r.Losses) != 3 {
		t.Errorf("%+v", r)
	}
	// The tables hold the old values, and the new ones cover most of them.
	if lost := compare(t, m, true); lost > 40 {
		t.Error("lost", lost)
	}
	if _, err := Run(vfs.NewMem(), "d", "new", nil); err == nil {
		t.Error("repaired nothing")
	}
}
