package vfs

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// both runs a test on the disk and in memory.
func both(t *testing.T, f func(t *testing.T, fs FS, dir string)) {
	t.Run("os", func(t *testing.T) { f(t, OS{}, t.TempDir()) })
	t.Run("mem", func(t *testing.T) { f(t, NewMem(), "data") })
}

func write(t *testing.T, fs FS, name, text string) File {
	t.Helper()
	f, err := fs.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	return f
}

func text(t *testing.T, fs FS, name string) string {
	t.Helper()
	b, err := ReadFile(fs, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFiles(t *testing.T) {
	both(t, func(t *testing.T, sys FS, dir string) {
		dir = filepath.Join(dir, "a", "b")
		if err := sys.MkdirAll(dir); err != nil {
			t.Fatal(err)
		}
		one, two := filepath.Join(dir, "one"), filepath.Join(dir, "two")
		f := write(t, sys, one, "hello")
		if _, err := f.Write([]byte(" there")); err != nil || f.Sync() != nil || f.Close() != nil {
			t.Fatal(err)
		}
		if err := WriteFile(sys, two, []byte("old")); err != nil {
			t.Fatal(err)
		}
		if err := sys.Rename(one, two); err != nil {
			t.Fatal(err)
		}
		if err := sys.SyncDir(dir); err != nil {
			t.Fatal(err)
		}
		if s := text(t, sys, two); s != "hello there" {
			t.Error(s)
		}
		if _, err := sys.Open(one); !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
		f, err := sys.Open(two)
		if err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 5)
		if n, err := f.ReadAt(b, 6); n != 5 || err != nil || string(b) != "there" {
			t.Error(n, err, string(b))
		}
		if n, err := f.ReadAt(b, 9); n != 2 || err == nil {
			t.Error("past the end", n, err)
		}
		_ = f.Close()
		if err := Copy(sys, two, one); err != nil || text(t, sys, one) != "hello there" {
			t.Error(err)
		}
		if names, err := sys.List(dir); err != nil || !slices.Equal(names, []string{"one", "two"}) {
			t.Error(names, err)
		}
		if err := sys.Remove(two); err != nil {
			t.Error(err)
		}
		if err := sys.Remove(two); err == nil {
			t.Error("removed it twice")
		}
	})
}

func TestLock(t *testing.T) {
	both(t, func(t *testing.T, fs FS, dir string) {
		name := filepath.Join(dir, "LOCK")
		l, err := fs.Lock(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fs.Lock(name); !errors.Is(err, ErrLocked) {
			t.Error(err)
		}
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		if l, err = fs.Lock(name); err != nil {
			t.Fatal(err)
		}
		_ = l.Close()
	})
}

func TestCrash(t *testing.T) {
	m := NewMem()
	f := write(t, m, "d/log", "kept")
	if err := errors.Join(f.Sync(), m.SyncDir("d")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(" lost")); err != nil {
		t.Fatal(err)
	}
	if err := write(t, m, "d/new", "synced, but its name was not").Sync(); err != nil {
		t.Fatal(err)
	}
	after := m.Crash(nil)
	if names, _ := after.List("d"); len(names) != 1 || text(t, after, "d/log") != "kept" {
		t.Error(names)
	}
	// A rename that was not synced leaves both files as they were.
	if err := m.Rename("d/new", "d/log"); err != nil {
		t.Fatal(err)
	}
	if text(t, m.Crash(nil), "d/log") != "kept" {
		t.Error("the rename was kept")
	}
	seen := map[string]bool{}
	for i := range uint64(300) {
		after := m.Crash(rand.New(rand.NewPCG(i, 1)))
		s := text(t, after, "d/log")
		if !strings.HasPrefix(s, "kept") && !strings.HasPrefix(s, "synced") {
			t.Fatalf("%q", s)
		}
		seen[s] = true
	}
	for _, s := range []string{"kept", "kept lo", "kept lost", "kept\x00", "synced, but its name was not"} {
		if !seen[s] {
			t.Errorf("never saw %q", s)
		}
	}
}

func TestFaults(t *testing.T) {
	m, broken := NewMem(), errors.New("no space")
	f := write(t, m, "d/f", "abc")
	m.Hook = func(op, name string) error {
		if op == "write" && name == "d/f" {
			return broken
		}
		return nil
	}
	if _, err := f.Write([]byte("d")); !errors.Is(err, broken) || text(t, m, "d/f") != "abc" {
		t.Error(err)
	}
	c := m.Clone()
	if err := c.Damage("d/f", 1); err != nil || text(t, c, "d/f") == "abc" || text(t, m, "d/f") != "abc" {
		t.Error("damage", err)
	}
	if c.Damage("d/f", 9) == nil || c.Damage("d/x", 0) == nil {
		t.Error("damaged nothing")
	}
}
