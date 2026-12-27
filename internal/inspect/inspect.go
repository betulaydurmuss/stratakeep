// Package inspect looks into single files of a store.
package inspect

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/betulaydurmuss/stratakeep/internal/batch"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/record"
	"github.com/betulaydurmuss/stratakeep/internal/table"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Entry is a version of a key.
type Entry struct {
	Seq    uint64 `json:"seq"`
	Delete bool   `json:"delete,omitempty"`
	Key    []byte `json:"key"`
	Value  []byte `json:"value"`
}

// Table is what is in a table.
type Table struct {
	Size        int64             `json:"size"`
	FilterBytes int               `json:"filter_bytes"`
	Props       table.Props       `json:"props"`
	Blocks      []table.BlockInfo `json:"blocks"`
	// Entries are the first ones.
	Entries []Entry `json:"entries"`
}

// OpenTable reads a table with up to limit entries.
func OpenTable(sys vfs.FS, path string, limit int) (*Table, error) {
	f, err := sys.Open(path)
	if err != nil {
		return nil, err
	}
	r, err := table.Open(f, 0, nil)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	t := &Table{Size: r.Size(), FilterBytes: r.FilterBytes(), Props: r.Props(), Entries: []Entry{}}
	t.Blocks, err = r.Blocks(func(k, v []byte) error {
		if len(t.Entries) < limit {
			t.Entries = append(t.Entries, Entry{key.Seq(k), key.KindOf(k) == key.Delete, key.User(k), v})
		}
		return nil
	})
	return t, err
}

// Record is a batch in a log.
type Record struct {
	Offset  int64   `json:"offset"`
	Entries []Entry `json:"entries"`
}

// Log is what is in a log.
type Log struct {
	Size    int64 `json:"size"`
	Records int   `json:"records"`
	Writes  int   `json:"writes"`
	// Last are the batches at the end, the oldest first.
	Last []Record `json:"last"`
	// Damage says where the log stops making sense, if it does.
	Damage string `json:"damage,omitempty"`
	// Loose is the number of bytes from there on, and More tells that there
	// are good records behind it.
	Loose int64 `json:"loose,omitempty"`
	More  bool  `json:"more,omitempty"`
}

// OpenLog reads a log and keeps the last batches, up to limit. If each is not
// nil it gets every entry.
func OpenLog(sys vfs.FS, path string, limit int, each func(Entry)) (*Log, error) {
	data, err := vfs.ReadFile(sys, path)
	if err != nil {
		return nil, err
	}
	l := &Log{Size: int64(len(data)), Last: []Record{}}
	r := record.NewReader(data)
	for {
		rec := Record{Offset: r.Offset()}
		p, err := r.Next()
		if errors.Is(err, io.EOF) {
			return l, nil
		}
		if d := (*record.Damage)(nil); errors.As(err, &d) {
			l.Damage, l.Loose, l.More = err.Error(), d.Left, d.More
			return l, nil
		}
		err = batch.Each(p, func(seq uint64, kind key.Kind, k, v []byte) {
			rec.Entries = append(rec.Entries, Entry{seq, kind == key.Delete, k, v})
		})
		if err != nil {
			l.Damage, l.Loose, l.More = err.Error(), l.Size-rec.Offset, true
			return l, nil
		}
		l.Records++
		l.Writes += len(rec.Entries)
		if each != nil {
			for _, e := range rec.Entries {
				each(e)
			}
		}
		if limit > 0 {
			if len(l.Last) == limit {
				l.Last = append(l.Last[:0], l.Last[1:]...)
			}
			l.Last = append(l.Last, rec)
		}
	}
}

// Kind of a file, from its name.
type Kind string

// The kinds.
const (
	KindTable    Kind = "table"
	KindLog      Kind = "log"
	KindManifest Kind = "manifest"
)

// KindOf tells what a file is.
func KindOf(path string) (Kind, error) {
	name := filepath.Base(path)
	switch _, isManifest := manifest.Number(name); {
	case isManifest:
		return KindManifest, nil
	case strings.HasSuffix(name, manifest.TableExt):
		return KindTable, nil
	case strings.HasSuffix(name, manifest.LogExt):
		return KindLog, nil
	}
	return "", fmt.Errorf("%s is no table (.sst), log (.log) or manifest", name)
}
