package levels

import (
	"bytes"
	"fmt"
	"math"
	"slices"
)

// The strategies. Leveled keeps one run per level, which is good for reading
// and for space. Tiered lets runs pile up before it merges them, so that
// every entry is written less often.
const (
	Leveled = "leveled"
	Tiered  = "tiered"
)

// Strategies lists them.
var Strategies = []string{Leveled, Tiered}

// Config is what decides about merges.
type Config struct {
	Strategy string
	// Runs is the number of runs at which level 0 is merged, and with
	// Tiered any level.
	Runs int
	// Base is the size that level 1 may have. Every other may have Growth
	// times as much as the one above.
	Base   int64
	Growth int
}

// Limit is the size that a level may have.
func (c Config) Limit(level int) int64 {
	limit := float64(c.Base) * math.Pow(float64(c.Growth), float64(level-1))
	return int64(min(limit, math.MaxInt64/2))
}

// Job is a merge: tables that become new ones in the level To.
type Job struct {
	Reason string
	Inputs []*File
	To     int
	// Run is the run that the new tables join, or 0 for one of their own.
	Run uint64
	// Move is set if the tables can just be taken to another level.
	Move bool
}

// Score tells how much a level needs a merge; from 1 on it gets one.
func (c Config) Score(v *Version, level int) float64 {
	runs := len(v.Levels[level])
	switch {
	case level == 0 || c.Strategy == Tiered:
		return float64(runs) / float64(c.Runs)
	case runs > 1:
		// Left behind by the other strategy.
		return float64(runs)
	case level == Count-1:
		return 0
	}
	return float64(v.Size(level)) / float64(c.Limit(level))
}

// Pick returns the merge that is needed most, or nil. The cursors hold for
// every level the last key that was merged, so that all get their turn.
func (c Config) Pick(v *Version, cursors *[Count][]byte) *Job {
	level, score := 0, 0.0
	for i := range Count {
		if s := c.Score(v, i); s > score {
			level, score = i, s
		}
	}
	if score < 1 {
		return nil
	}
	if c.Strategy == Tiered {
		return c.tier(v, level)
	}
	if level > 0 && len(v.Levels[level]) > 1 {
		return &Job{Reason: fmt.Sprintf("level %d has %d runs", level, len(v.Levels[level])), Inputs: all(v.Levels[level]), To: level}
	}
	return c.sink(v, level, cursors)
}

func all(runs []*Run) []*File {
	var list []*File
	for _, r := range runs {
		list = append(list, r.Files...)
	}
	return list
}

// tier merges all runs of a level into one of the next.
func (c Config) tier(v *Version, level int) *Job {
	return &Job{
		Reason: fmt.Sprintf("level %d has %d runs", level, len(v.Levels[level])),
		Inputs: all(v.Levels[level]), To: min(level+1, Count-1),
	}
}

// sink merges tables of a level into the run of the next: all of level 0,
// one of the others.
func (c Config) sink(v *Version, level int, cursors *[Count][]byte) *Job {
	j := &Job{To: level + 1}
	if level == 0 {
		j.Inputs = all(v.Levels[0])
		j.Reason = fmt.Sprintf("level 0 has %d runs", len(v.Levels[0]))
	} else {
		j.Inputs = []*File{next(v.Levels[level][0].Files, cursors[level])}
		cursors[level] = j.Inputs[0].Max
		j.Reason = fmt.Sprintf("level %d is over its size", level)
	}
	below := v.Levels[level+1]
	if len(below) == 0 {
		j.Move = len(j.Inputs) == 1
		return j
	}
	first, last := span(j.Inputs)
	if len(below) > 1 {
		// Joining one of several runs would put new entries behind old ones.
		j.Inputs = append(j.Inputs, all(below)...)
		return j
	}
	hit := below[0].Overlap(first, last)
	j.Run = below[0].ID
	j.Move = len(hit) == 0 && len(j.Inputs) == 1
	j.Inputs = append(j.Inputs, hit...)
	return j
}

// next returns the first table behind the cursor, or the first of all.
func next(files []*File, cursor []byte) *File {
	for _, f := range files {
		if cursor == nil || bytes.Compare(f.Min, cursor) > 0 {
			return f
		}
	}
	return files[0]
}

func span(files []*File) (first, last []byte) {
	first, last = files[0].Min, files[0].Max
	for _, f := range files[1:] {
		if bytes.Compare(f.Min, first) < 0 {
			first = f.Min
		}
		if bytes.Compare(f.Max, last) > 0 {
			last = f.Max
		}
	}
	return first, last
}

// Whole returns the merge of everything into one run in the deepest level that
// is needed, or nil if there are no tables.
func (c Config) Whole(v *Version) *Job {
	files := v.Files()
	if len(files) == 0 {
		return nil
	}
	to := max(v.Deepest(), 1)
	if c.Strategy == Leveled {
		var size int64
		for _, f := range files {
			size += f.Size
		}
		for to < Count-1 && size > c.Limit(to) {
			to++
		}
	}
	return &Job{Reason: "asked for", Inputs: files, To: to}
}

// Older reports whether tables outside of the merge may have older versions
// of a key than its result will hold.
func (j *Job) Older(v *Version, user []byte) bool {
	for level := j.To; level < Count; level++ {
		for _, r := range v.Levels[level] {
			if f := r.Find(user); f != nil && !slices.Contains(j.Inputs, f) {
				return true
			}
		}
	}
	return false
}
