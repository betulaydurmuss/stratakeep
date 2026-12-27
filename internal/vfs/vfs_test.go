package vfs

import (
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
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
