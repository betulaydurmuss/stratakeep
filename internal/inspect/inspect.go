// Package inspect looks into single files of a store.
package inspect

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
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
