// Package manifest keeps the list of tables on the disk. A manifest is a log
// of edits; the file CURRENT names the one that counts.
package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/record"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Current is the name of the file that names the manifest.
const Current = "CURRENT"

const prefix = "MANIFEST-"

// Name of a manifest.
func Name(num uint64) string { return fmt.Sprintf("%s%06d", prefix, num) }

// Number returns the number in the name of a manifest.
func Number(name string) (uint64, bool) {
	s, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

// Edit is a step of the store.
type Edit struct {
	levels.Edit
	// Log is the oldest log that is still needed.
	Log uint64 `json:"log,omitempty"`
	// Next is a file number that was not used so far.
	Next uint64 `json:"next,omitempty"`
	// Seq is the highest sequence number in the tables.
	Seq uint64 `json:"seq,omitempty"`
}

// State is what the edits add up to.
type State struct {
	Version *levels.Version
	Log     uint64
	Next    uint64
	Seq     uint64
}

// Add makes an edit part of the state.
func (s *State) Add(e Edit) error {
	v, err := s.Version.Apply(e.Edit)
	if err != nil {
		return err
	}
	s.Version = v
	s.Log, s.Next, s.Seq = max(s.Log, e.Log), max(s.Next, e.Next), max(s.Seq, e.Seq)
	return nil
}

// ErrNone is returned if the directory has no store.
var ErrNone = errors.New("no store here")

// ErrCorrupt is wrapped by errors about the content of the files.
var ErrCorrupt = errors.New("corrupt manifest")

// Read returns the state in a directory and the number of its manifest. If
// each is not nil it gets every edit.
func Read(sys vfs.FS, dir string, each func(Edit)) (State, uint64, error) {
	s := State{Version: &levels.Version{}}
	b, err := vfs.ReadFile(sys, filepath.Join(dir, Current))
	if errors.Is(err, fs.ErrNotExist) {
		return s, 0, ErrNone
	}
	if err != nil {
		return s, 0, err
	}
	name := strings.TrimSpace(string(b))
	num, ok := Number(name)
	if !ok {
		return s, 0, fmt.Errorf("%w: CURRENT names %q", ErrCorrupt, name)
	}
	s, err = ReadFile(sys, dir, name, each)
	return s, num, err
}

// ReadFile returns what the edits in one manifest add up to.
func ReadFile(sys vfs.FS, dir, name string, each func(Edit)) (State, error) {
	s := State{Version: &levels.Version{}}
	data, err := vfs.ReadFile(sys, filepath.Join(dir, name))
	if err != nil {
		return s, fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	r := record.NewReader(data)
	n := 0
	for ; ; n++ {
		p, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if d := (*record.Damage)(nil); errors.As(err, &d) {
			// The end of an edit that a crash cut off never counted.
			if d.More || n == 0 {
				return s, fmt.Errorf("%w: %s: %w", ErrCorrupt, name, err)
			}
			break
		}
		var e Edit
		if err := json.Unmarshal(p, &e); err != nil {
			return s, fmt.Errorf("%w: %s: %w", ErrCorrupt, name, err)
		}
		if err := s.Add(e); err != nil {
			return s, fmt.Errorf("%w: %s: %w", ErrCorrupt, name, err)
		}
		if each != nil {
			each(e)
		}
	}
	if n == 0 {
		return s, fmt.Errorf("%w: %s is empty", ErrCorrupt, name)
	}
	return s, nil
}

// Log is a manifest that is written.
type Log struct {
	f    vfs.File
	size int64
}

// Create writes a manifest that starts with the whole state, and makes it
// the one that counts. The tables in the state have to be on the disk.
func Create(sys vfs.FS, dir string, num uint64, s State) (*Log, error) {
	f, err := sys.Create(filepath.Join(dir, Name(num)))
	if err != nil {
		return nil, err
	}
	l := &Log{f: f}
	err = l.Append(Edit{Edit: levels.Edit{In: s.Version.Files()}, Log: s.Log, Next: s.Next, Seq: s.Seq})
	if err == nil {
		err = point(sys, dir, num)
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return l, nil
}

// point lets CURRENT name a manifest. There is no moment without a CURRENT.
func point(sys vfs.FS, dir string, num uint64) error {
	tmp := filepath.Join(dir, Current+".tmp")
	if err := vfs.WriteFile(sys, tmp, []byte(Name(num)+"\n")); err != nil {
		return err
	}
	// The manifest has to have its name before CURRENT uses it.
	if err := sys.SyncDir(dir); err != nil {
		return err
	}
	if err := sys.Rename(tmp, filepath.Join(dir, Current)); err != nil {
		return err
	}
	return sys.SyncDir(dir)
}

// Append writes an edit. When it returns the edit is on the disk.
func (l *Log) Append(e Edit) error {
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	b = record.Append(nil, b)
	n, err := l.f.Write(b)
	l.size += int64(n)
	if err != nil {
		return err
	}
	return l.f.Sync()
}

// Size of the file.
func (l *Log) Size() int64 { return l.size }

// Close closes the file.
func (l *Log) Close() error { return l.f.Close() }
