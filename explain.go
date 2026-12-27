package stratakeep

import (
	"time"

	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/measure"
	"github.com/betulaydurmuss/stratakeep/internal/skip"
	"github.com/betulaydurmuss/stratakeep/internal/table"
)

// What a lookup may find at a place.
const (
	StepValue   = "value"   // the key with its value
	StepDeleted = "deleted" // a deletion, which ends the search as well
	StepRange   = "range"   // no table there reaches over the key
	StepFilter  = "filter"  // the filter says that the key is not there
	StepMissing = "missing" // nothing, though a block was read
)

// Step is a place where a lookup was.
type Step struct {
	// Level is -1 for the memory.
	Level int    `json:"level"`
	Run   uint64 `json:"run"`
	Table uint64 `json:"table"`
	// Result is one of the constants above.
	Result string `json:"result"`
	// Blocks were read, of which Cached came from the cache.
	Blocks int `json:"blocks"`
	Cached int `json:"cached"`
	// Seq is the number of the write that was found.
	Seq uint64 `json:"seq,omitempty"`
}

func resultOf(found []byte) string {
	if key.KindOf(found) == key.Delete {
		return StepDeleted
	}
	return StepValue
}

func memoryStep(hit bool, it *skip.Iter) Step {
	s := Step{Level: -1, Result: StepMissing}
	if hit {
		s.Result, s.Seq = resultOf(it.Key()), key.Seq(it.Key())
	}
	return s
}

func tableStep(level int, run *levels.Run, f *levels.File, p table.Probe, found []byte) Step {
	s := Step{Level: level, Run: run.ID, Result: StepRange, Blocks: p.Blocks, Cached: p.Cached}
	if f == nil {
		return s
	}
	s.Table = f.Num
	switch {
	case found != nil:
		s.Result, s.Seq = resultOf(found), key.Seq(found)
	case p.Filtered:
		s.Result = StepFilter
	default:
		s.Result = StepMissing
	}
	return s
}

// Path is the way of a lookup.
type Path struct {
	Found bool   `json:"found"`
	Value []byte `json:"value"`
	// Steps go down from the memory to where the search ended.
	Steps []Step        `json:"steps"`
	Took  time.Duration `json:"took_ns"`
}

// Explain looks a key up and tells where it was looked for.
func (db *DB) Explain(k []byte) (Path, error) {
	v, err := db.view(nil)
	if err != nil {
		return Path{}, err
	}
	defer v.release()
	p := Path{Steps: []Step{}}
	start := measure.Clock()
	found, value, err := v.find(k, func(s Step) { p.Steps = append(p.Steps, s) })
	p.Took = measure.Clock() - start
	if err != nil {
		return p, err
	}
	if p.Found = found != nil && key.KindOf(found) == key.Set; p.Found {
		p.Value = append([]byte{}, value...)
	}
	return p, nil
}
