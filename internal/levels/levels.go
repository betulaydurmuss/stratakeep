// Package levels knows which tables a store consists of, and which of them
// should be merged next. New tables arrive in level 0 and sink from there.
//
// A level is a list of runs. The tables of a run share no key, so a lookup
// needs one of them at most; of the runs it needs all, the newest first.
package levels

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
)

// Count is the number of levels.
const Count = 7

// File is a table and its place.
type File struct {
	Num     uint64 `json:"num"`
	Level   int    `json:"level"`
	Run     uint64 `json:"run"`
	Size    int64  `json:"size"`
	Entries uint64 `json:"entries"`
	Deletes uint64 `json:"deletes"`
	MinSeq  uint64 `json:"min_seq"`
	MaxSeq  uint64 `json:"max_seq"`
	// Min and Max are the first and the last key.
	Min []byte `json:"min"`
	Max []byte `json:"max"`
}

func (f *File) has(user []byte) bool {
	return bytes.Compare(f.Min, user) <= 0 && bytes.Compare(user, f.Max) <= 0
}

// Run is a list of tables in the order of their keys.
type Run struct {
	ID    uint64  `json:"id"`
	Files []*File `json:"files"`
}

// Find returns the table that may have the key, or nil.
func (r *Run) Find(user []byte) *File {
	i := sort.Search(len(r.Files), func(i int) bool { return bytes.Compare(r.Files[i].Max, user) >= 0 })
	if i < len(r.Files) && r.Files[i].has(user) {
		return r.Files[i]
	}
	return nil
}

// Overlap returns the tables that have keys from first to last.
func (r *Run) Overlap(first, last []byte) []*File {
	from := sort.Search(len(r.Files), func(i int) bool { return bytes.Compare(r.Files[i].Max, first) >= 0 })
	to := sort.Search(len(r.Files), func(i int) bool { return bytes.Compare(r.Files[i].Min, last) > 0 })
	return r.Files[from:max(from, to)]
}

// Size of all tables.
func (r *Run) Size() int64 {
	var n int64
	for _, f := range r.Files {
		n += f.Size
	}
	return n
}

// Version is the set of tables at one time. It never changes.
type Version struct {
	// Levels hold their runs from the newest to the oldest.
	Levels [Count][]*Run
}

// Edit is the step from one version to the next. A table that moves is
// taken out and added at its new place.
type Edit struct {
	Out []uint64 `json:"out,omitempty"`
	In  []*File  `json:"in,omitempty"`
}

// Files lists all tables, from the newest run to the oldest.
func (v *Version) Files() []*File {
	var list []*File
	for _, runs := range v.Levels {
		for _, r := range runs {
			list = append(list, r.Files...)
		}
	}
	return list
}

// Size of a level.
func (v *Version) Size(level int) int64 {
	var n int64
	for _, r := range v.Levels[level] {
		n += r.Size()
	}
	return n
}

// Apply returns the version after the edit.
func (v *Version) Apply(e Edit) (*Version, error) {
	out := make(map[uint64]bool, len(e.Out))
	for _, n := range e.Out {
		out[n] = true
	}
	files := v.Files()
	kept := slices.DeleteFunc(slices.Clone(files), func(f *File) bool { return out[f.Num] })
	if len(files)-len(kept) != len(out) {
		return nil, errors.New("takes out a table that is not there")
	}
	return Build(append(kept, e.In...))
}

// Build makes a version of tables, and checks that they fit together.
func Build(files []*File) (*Version, error) {
	v := &Version{}
	type place struct {
		level int
		run   uint64
	}
	runs, nums := map[place]*Run{}, map[uint64]bool{}
	for _, f := range files {
		if f.Level < 0 || f.Level >= Count {
			return nil, fmt.Errorf("table %d is in level %d", f.Num, f.Level)
		}
		if nums[f.Num] {
			return nil, fmt.Errorf("table %d is there twice", f.Num)
		}
		nums[f.Num] = true
		at := place{f.Level, f.Run}
		if runs[at] == nil {
			runs[at] = &Run{ID: f.Run}
			v.Levels[f.Level] = append(v.Levels[f.Level], runs[at])
		}
		runs[at].Files = append(runs[at].Files, f)
	}
	for _, level := range v.Levels {
		slices.SortFunc(level, func(a, b *Run) int { return cmp.Compare(b.ID, a.ID) })
	}
	for at, r := range runs {
		slices.SortFunc(r.Files, func(a, b *File) int { return bytes.Compare(a.Min, b.Min) })
		for i, f := range r.Files {
			if bytes.Compare(f.Min, f.Max) > 0 {
				return nil, fmt.Errorf("table %d ends before it starts", f.Num)
			}
			if i > 0 && bytes.Compare(r.Files[i-1].Max, f.Min) >= 0 {
				return nil, fmt.Errorf("tables %d and %d in level %d share keys", r.Files[i-1].Num, f.Num, at.level)
			}
		}
	}
	return v, nil
}

// Deepest is the lowest level that has tables, or 0.
func (v *Version) Deepest() int {
	for i := Count - 1; i > 0; i-- {
		if len(v.Levels[i]) > 0 {
			return i
		}
	}
	return 0
}
