// Package check reads all of a store and says what is wrong with it.
package check

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/betulaydurmuss/stratakeep/internal/inspect"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/table"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Finding is something about a file. If it is not Bad, the store can live
// with it.
type Finding struct {
	Bad  bool   `json:"bad"`
	File string `json:"file"`
	What string `json:"what"`
}

// Report of a check.
type Report struct {
	Dir      string    `json:"dir"`
	Tables   int       `json:"tables"`
	Blocks   int       `json:"blocks"`
	Entries  uint64    `json:"entries"`
	Bytes    int64     `json:"bytes"`
	Logs     int       `json:"logs"`
	Writes   int       `json:"writes"`
	Findings []Finding `json:"findings"`
}

// OK reports whether nothing bad was found.
func (r *Report) OK() bool {
	for _, f := range r.Findings {
		if f.Bad {
			return false
		}
	}
	return true
}

func (r *Report) bad(file, format string, args ...any) {
	r.Findings = append(r.Findings, Finding{true, file, fmt.Sprintf(format, args...)})
}

func (r *Report) note(file, format string, args ...any) {
	r.Findings = append(r.Findings, Finding{false, file, fmt.Sprintf(format, args...)})
}

// Run checks the store in a directory. Nobody may have it open.
func Run(sys vfs.FS, dir string) (*Report, error) {
	names, err := sys.List(dir)
	if err != nil {
		return nil, err
	}
	r := &Report{Dir: dir, Findings: []Finding{}}
	state, num, err := manifest.Read(sys, dir, nil)
	if errors.Is(err, manifest.ErrNone) && !holds(names) {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	if err != nil {
		// Without it nobody knows which files count.
		r.bad(manifest.Current, "%v", err)
		return r, nil
	}
	lock, err := sys.Lock(filepath.Join(dir, manifest.Lock))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	defer lock.Close()
	known := map[uint64]bool{}
	for _, f := range state.Version.Files() {
		known[f.Num] = true
		r.table(sys, dir, f)
	}
	r.logs(sys, dir, names, state.Log)
	r.rest(names, known, state.Log, num)
	return r, nil
}

func holds(names []string) bool {
	for _, n := range names {
		if _, _, ok := manifest.Parse(n); ok {
			return true
		}
	}
	return false
}

func (r *Report) table(sys vfs.FS, dir string, f *levels.File) {
	name := manifest.TableName(f.Num)
	r.Tables++
	file, err := sys.Open(filepath.Join(dir, name))
	if err != nil {
		r.bad(name, "cannot be opened: %v", err)
		return
	}
	t, err := table.Open(file, f.Num, nil)
	if err != nil {
		r.bad(name, "%v", err)
		return
	}
	defer t.Close()
	p := t.Props()
	r.Blocks += p.Blocks
	r.Entries += p.Entries
	r.Bytes += t.Size()
	if t.Size() != f.Size || p.Entries != f.Entries || p.Deletes != f.Deletes || p.MinSeq != f.MinSeq || p.MaxSeq != f.MaxSeq || !bytes.Equal(p.Min, f.Min) || !bytes.Equal(p.Max, f.Max) {
		r.bad(name, "is not the table that the manifest describes")
	}
	for _, what := range t.Verify() {
		r.bad(name, "%s", what)
	}
}

func (r *Report) logs(sys vfs.FS, dir string, names []string, first uint64) {
	var logs []uint64
	for _, n := range names {
		if num, ext, ok := manifest.Parse(n); ok && ext == manifest.LogExt && num >= first {
			logs = append(logs, num)
		}
	}
	if len(logs) > 0 && logs[0] != first && first > 0 {
		r.bad(manifest.LogName(first), "is missing, but there are later logs")
	}
	for i, num := range logs {
		name := manifest.LogName(num)
		l, err := inspect.OpenLog(sys, filepath.Join(dir, name), 0, nil)
		if err != nil {
			r.bad(name, "%v", err)
			continue
		}
		r.Logs++
		r.Writes += l.Writes
		switch {
		case l.Damage == "":
		case l.More || i < len(logs)-1:
			r.bad(name, "%s", l.Damage)
		default:
			r.note(name, "ends in the middle of a write, as after a crash: %d bytes will be left out", l.Loose)
		}
	}
}

// rest mentions files that belong to nothing.
func (r *Report) rest(names []string, known map[uint64]bool, log, current uint64) {
	for _, n := range names {
		if num, ext, ok := manifest.Parse(n); ok {
			if ext == manifest.TableExt && !known[num] || ext == manifest.LogExt && num < log {
				r.note(n, "is not used any more, the next start removes it")
			}
		} else if num, ok := manifest.Number(n); ok && num != current {
			r.note(n, "is an old manifest, the next start removes it")
		}
	}
}
