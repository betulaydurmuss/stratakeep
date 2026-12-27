// Package salvage builds a new store from what can still be read of a
// damaged one.
package salvage

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/inspect"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/merge"
	"github.com/betulaydurmuss/stratakeep/internal/skip"
	"github.com/betulaydurmuss/stratakeep/internal/table"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Loss is something that could not be read.
type Loss struct {
	File string `json:"file"`
	What string `json:"what"`
}

// Report of a repair.
type Report struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Guessed is set if the manifest could not be read. Then every table in
	// the directory was taken, and keys that were deleted may be back.
	Guessed bool   `json:"guessed"`
	Tables  int    `json:"tables"`
	Logs    int    `json:"logs"`
	Keys    int    `json:"keys"`
	Losses  []Loss `json:"losses"`
}

func (r *Report) lose(file string, err error) {
	r.Losses = append(r.Losses, Loss{file, err.Error()})
}

// Run reads the store in from, and writes what it finds to a new one in to.
// It changes nothing in from.
func Run(sys vfs.FS, from, to string, opt *stratakeep.Options) (*Report, error) {
	names, err := sys.List(from)
	if err != nil {
		return nil, err
	}
	if old, err := sys.List(to); err == nil && len(old) > 0 {
		return nil, fmt.Errorf("%s is not empty", to)
	}
	lock, err := sys.Lock(filepath.Join(from, manifest.Lock))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", from, err)
	}
	defer lock.Close()
	r := &Report{From: from, To: to, Losses: []Loss{}}
	list, closers := r.sources(sys, from, names)
	defer func() {
		for _, c := range closers {
			_ = c.Close()
		}
	}()
	if len(list) == 0 {
		return nil, fmt.Errorf("%s: no table and no log that could be read", from)
	}
	var o stratakeep.Options
	if opt != nil {
		o = *opt
	}
	o.NoSync, o.ReadOnly, o.MustExist = true, false, false
	db, err := stratakeep.OpenOn(sys, to, &o)
	if err != nil {
		return nil, err
	}
	err = r.fill(db, merge.New(list...))
	if err == nil {
		err = db.Compact()
	}
	return r, errors.Join(err, db.Close())
}

// sources returns iterators over all that can be read.
func (r *Report) sources(sys vfs.FS, from string, names []string) (list []merge.Iter, closers []*table.Reader) {
	state, _, err := manifest.Read(sys, from, nil)
	if err != nil {
		r.Guessed = true
		r.lose(manifest.Current, err)
	}
	known := map[uint64]bool{}
	for _, f := range state.Version.Files() {
		known[f.Num] = true
	}
	there := map[uint64]bool{}
	for _, name := range names {
		num, ext, ok := manifest.Parse(name)
		if !ok {
			continue
		}
		path := filepath.Join(from, name)
		switch {
		case ext == manifest.TableExt && (r.Guessed || known[num]):
			there[num] = true
			f, err := sys.Open(path)
			if err != nil {
				r.lose(name, err)
				continue
			}
			t, err := table.Open(f, num, nil)
			if err != nil {
				r.lose(name, err)
				continue
			}
			r.Tables++
			closers = append(closers, t)
			list = append(list, t.Good(func(err error) { r.lose(name, err) }))
		case ext == manifest.LogExt && (r.Guessed || num >= state.Log):
			mem := skip.New()
			l, err := inspect.OpenLog(sys, path, 0, func(e inspect.Entry) {
				kind := key.Set
				if e.Delete {
					kind = key.Delete
				}
				mem.Add(key.Make(e.Key, e.Seq, kind), e.Value)
			})
			if err != nil {
				r.lose(name, err)
				continue
			}
			if l.Damage != "" {
				r.lose(name, errors.New(l.Damage))
			}
			r.Logs++
			list = append(list, mem.Iter())
		}
	}
	for _, f := range state.Version.Files() {
		if !there[f.Num] {
			r.lose(manifest.TableName(f.Num), errors.New("is missing"))
		}
	}
	return list, closers
}

// fill writes the newest version of every key.
func (r *Report) fill(db *stratakeep.DB, it merge.Iter) error {
	keep := merge.NewKeeper([]uint64{key.MaxSeq}, func([]byte) bool { return false })
	var b stratakeep.Batch
	size := 0
	for it.First(); it.Valid(); it.Next() {
		if !keep.Keep(it.Key()) {
			continue
		}
		b.Put(key.User(it.Key()), it.Value())
		r.Keys++
		if size += len(it.Key()) + len(it.Value()); size > 1<<20 {
			if err := db.Write(&b); err != nil {
				return err
			}
			b.Reset()
			size = 0
		}
	}
	return errors.Join(it.Err(), db.Write(&b))
}
