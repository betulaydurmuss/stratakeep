// Package vfs is what the store needs of a file system: the one of the
// machine, and one in memory that can lose power.
package vfs

import (
	"errors"
	"io"
)

// File is written from its start to its end, or read at any place.
type File interface {
	io.Writer
	io.ReaderAt
	io.Closer
	// Sync returns when everything written so far would outlive a crash.
	Sync() error
	Size() (int64, error)
}

// FS holds files.
type FS interface {
	// Create makes an empty file for writing, in place of an older one.
	Create(name string) (File, error)
	Open(name string) (File, error)
	Remove(name string) error
	// Rename replaces an older file of the new name in one step.
	Rename(from, to string) error
	// Link makes the file appear under a second name.
	Link(from, to string) error
	// List names the files in a directory in order.
	List(dir string) ([]string, error)
	MkdirAll(dir string) error
	// SyncDir makes files that were created, renamed or removed stay so.
	SyncDir(dir string) error
	// Lock keeps others from using the directory until it is closed.
	Lock(name string) (io.Closer, error)
}

// ErrLocked is returned by Lock if somebody else holds it.
var ErrLocked = errors.New("in use by another process")

// ReadFile returns the whole of a file.
func ReadFile(fs FS, name string) ([]byte, error) {
	f, err := fs.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	size, err := f.Size()
	if err != nil {
		return nil, err
	}
	b := make([]byte, size)
	if n, err := f.ReadAt(b, 0); err != nil && (!errors.Is(err, io.EOF) || n < len(b)) {
		return nil, err
	}
	return b, nil
}

// WriteFile writes a file that is on the disk when it returns. The caller
// has to sync the directory.
func WriteFile(fs FS, name string, data []byte) error {
	f, err := fs.Create(name)
	if err != nil {
		return err
	}
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// Copy puts a file under another name, as a link if both can share it.
func Copy(fs FS, from, to string) error {
	if fs.Link(from, to) == nil {
		return nil
	}
	in, err := fs.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	size, err := in.Size()
	if err != nil {
		return err
	}
	out, err := fs.Create(to)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, io.NewSectionReader(in, 0, size)); err == nil {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}
