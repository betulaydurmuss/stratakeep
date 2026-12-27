package vfs

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"sync"
)

// Mem is a file system in memory. It keeps apart what was written and what
// was synced, so that Crash can tell what would be left.
type Mem struct {
	// Hook is called before every change. If it returns an error the change
	// does not happen. Set it before the first use.
	Hook func(op, name string) error

	mu    sync.Mutex
	names map[string]*node
	// kept are the names that would outlive a crash, and pending the
	// changes to names since.
	kept    map[string]*node
	pending []change
	locks   map[string]bool
}

type node struct {
	data   []byte
	synced int
}

// change is what happened to a name: n is nil if it is gone.
type change struct {
	name string
	n    *node
	// with is a second name that changes in the same step.
	with string
}

// NewMem returns an empty file system.
func NewMem() *Mem {
	return &Mem{names: map[string]*node{}, kept: map[string]*node{}, locks: map[string]bool{}}
}

type memFile struct {
	m    *Mem
	n    *node
	name string
}

func clean(name string) string { return path.Clean(filepath.ToSlash(name)) }

func (m *Mem) hook(op, name string) error {
	if m.Hook == nil {
		return nil
	}
	return m.Hook(op, name)
}

func missing(op, name string) error { return &fs.PathError{Op: op, Path: name, Err: fs.ErrNotExist} }

func (f *memFile) Write(p []byte) (int, error) {
	if err := f.m.hook("write", f.name); err != nil {
		return 0, err
	}
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	f.n.data = append(f.n.data, p...)
	return len(p), nil
}

func (f *memFile) ReadAt(p []byte, off int64) (int, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	if off < 0 || off >= int64(len(f.n.data)) {
		return 0, io.EOF
	}
	n := copy(p, f.n.data[off:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (f *memFile) Sync() error {
	if err := f.m.hook("sync", f.name); err != nil {
		return err
	}
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	f.n.synced = len(f.n.data)
	return nil
}

func (f *memFile) Size() (int64, error) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	return int64(len(f.n.data)), nil
}

func (f *memFile) Close() error { return nil }

func (m *Mem) apply(names map[string]*node, c change) {
	if c.n == nil {
		delete(names, c.name)
		return
	}
	names[c.name] = c.n
	if c.with != "" {
		delete(names, c.with)
	}
}

func (m *Mem) change(c change) {
	m.apply(m.names, c)
	m.pending = append(m.pending, c)
}

// Create implements FS.
func (m *Mem) Create(name string) (File, error) {
	name = clean(name)
	if err := m.hook("create", name); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := &node{}
	m.change(change{name: name, n: n})
	return &memFile{m, n, name}, nil
}

// Open implements FS.
func (m *Mem) Open(name string) (File, error) {
	name = clean(name)
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[name]
	if n == nil {
		return nil, missing("open", name)
	}
	return &memFile{m, n, name}, nil
}

// Remove implements FS.
func (m *Mem) Remove(name string) error {
	name = clean(name)
	if err := m.hook("remove", name); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.names[name] == nil {
		return missing("remove", name)
	}
	m.change(change{name: name})
	return nil
}

// Rename implements FS.
func (m *Mem) Rename(from, to string) error {
	from, to = clean(from), clean(to)
	if err := m.hook("rename", to); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[from]
	if n == nil {
		return missing("rename", from)
	}
	m.change(change{name: to, n: n, with: from})
	return nil
}

// Link implements FS.
func (m *Mem) Link(from, to string) error {
	from, to = clean(from), clean(to)
	if err := m.hook("link", to); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[from]
	if n == nil {
		return missing("link", from)
	}
	m.change(change{name: to, n: n})
	return nil
}

// List implements FS.
func (m *Mem) List(dir string) ([]string, error) {
	dir = clean(dir)
	m.mu.Lock()
	defer m.mu.Unlock()
	var names []string
	for name := range m.names {
		if path.Dir(name) == dir {
			names = append(names, path.Base(name))
		}
	}
	slices.Sort(names)
	return names, nil
}

// MkdirAll implements FS. Directories are there as soon as they have files.
func (m *Mem) MkdirAll(string) error { return nil }

// SyncDir implements FS.
func (m *Mem) SyncDir(dir string) error {
	dir = clean(dir)
	if err := m.hook("syncdir", dir); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pending = slices.DeleteFunc(m.pending, func(c change) bool {
		if path.Dir(c.name) != dir {
			return false
		}
		m.apply(m.kept, c)
		return true
	})
	return nil
}

type memLock struct {
	m    *Mem
	name string
}

func (l memLock) Close() error {
	l.m.mu.Lock()
	defer l.m.mu.Unlock()
	delete(l.m.locks, l.name)
	return nil
}

// Lock implements FS.
func (m *Mem) Lock(name string) (io.Closer, error) {
	name = clean(name)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locks[name] {
		return nil, ErrLocked
	}
	m.locks[name] = true
	return memLock{m, name}, nil
}

// Damage changes one byte of a file, as a failing disk would.
func (m *Mem) Damage(name string, at int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.names[clean(name)]
	if n == nil {
		return missing("damage", name)
	}
	if at < 0 || at >= len(n.data) {
		return fmt.Errorf("damage %s: no byte %d", name, at)
	}
	n.data = slices.Clone(n.data)
	n.data[at] ^= 0x5a
	return nil
}

// Clone returns a copy that shares nothing with m.
func (m *Mem) Clone() *Mem {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := NewMem()
	for name, n := range m.names {
		c.names[name] = &node{slices.Clone(n.data), len(n.data)}
	}
	c.kept = maps.Clone(c.names)
	return c
}
