// Package bench puts a load on a store and measures how it copes.
package bench

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/measure"
)

// Workload is a kind of load.
type Workload struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Reads is set if it needs a store with keys in it.
	Reads bool `json:"reads"`
	do    func(w *worker, i int) error
}

// Workloads lists them.
var Workloads = []Workload{
	{"fill", "Write new keys in order", false, func(w *worker, i int) error { return w.put(i) }},
	{"random", "Write keys in no order", false, func(w *worker, _ int) error { return w.put(w.r.IntN(w.c.Keys)) }},
	{"read", "Read keys that are there", true, func(w *worker, _ int) error { return w.get(w.r.IntN(w.c.Keys), "") }},
	{"miss", "Read keys that are not there", true, func(w *worker, _ int) error { return w.get(w.r.IntN(w.c.Keys), "-") }},
	{"hot", "Read some keys far more often than others", true, func(w *worker, _ int) error { return w.get(int(w.zipf.Uint64()), "") }}, //nolint:gosec // below Keys
	{"scan", "Read 100 keys in a row", true, func(w *worker, _ int) error { return w.scan() }},
	{"mixed", "Read and write by turns", true, func(w *worker, i int) error {
		if i%2 == 0 {
			return w.put(w.r.IntN(w.c.Keys))
		}
		return w.get(w.r.IntN(w.c.Keys), "")
	}},
	{"delete", "Delete keys in no order", true, func(w *worker, _ int) error { return w.db.Delete(w.key(w.r.IntN(w.c.Keys), "")) }},
}

// Find returns the workload with a name.
func Find(name string) (Workload, error) {
	i := slices.IndexFunc(Workloads, func(w Workload) bool { return w.Name == name })
	if i < 0 {
		var names []string
		for _, w := range Workloads {
			names = append(names, w.Name)
		}
		return Workload{}, fmt.Errorf("workload %q: want one of %s", name, strings.Join(names, ", "))
	}
	return Workloads[i], nil
}

// Config of a run.
type Config struct {
	Workload string `json:"workload"`
	Ops      int    `json:"ops"`
	// Keys is the number of keys that there are to choose from.
	Keys       int    `json:"keys"`
	ValueBytes int    `json:"value_bytes"`
	Workers    int    `json:"workers"`
	Seed       uint64 `json:"seed"`
}

// Check looks for values that make no sense.
func (c Config) Check() error {
	if _, err := Find(c.Workload); err != nil {
		return err
	}
	if c.Ops < 1 || c.Keys < 1 || c.Workers < 1 || c.Workers > 1024 || c.ValueBytes < 0 || c.ValueBytes > stratakeep.MaxValue {
		return errors.New("ops, keys, workers and value size have to be above 0, workers at most 1024")
	}
	return nil
}

// Result of a run. The counters are those of this run only.
type Result struct {
	Config
	Took   time.Duration `json:"took_ns"`
	PerSec float64       `json:"per_sec"`
	measure.Summary
	Found int64 `json:"found"`
	// WriteAmp is the number of bytes written to the disk for each byte
	// that was written to the store, Tables the number of tables that a read
	// asked, and Blocks how many blocks it had to look into.
	WriteAmp float64       `json:"write_amp"`
	Tables   float64       `json:"tables_per_read"`
	Blocks   float64       `json:"blocks_per_read"`
	Stalled  time.Duration `json:"stalled_ns"`
}

type worker struct {
	db    *stratakeep.DB
	c     Config
	r     *rand.Rand
	zipf  *rand.Zipf
	value []byte
	found int64
	times measure.Histogram
}

func (w *worker) key(i int, suffix string) []byte { return fmt.Appendf(nil, "key%010d%s", i, suffix) }

func (w *worker) put(i int) error {
	// Half of a value repeats, so that packing has something to do.
	for j := 0; j < len(w.value)/2; j += 8 {
		n := w.r.Uint64()
		for b := j; b < min(j+8, len(w.value)/2); b++ {
			w.value[b] = byte(n)
			n >>= 8
		}
	}
	return w.db.Put(w.key(i, ""), w.value)
}

func (w *worker) get(i int, suffix string) error {
	_, err := w.db.Get(w.key(i, suffix))
	if errors.Is(err, stratakeep.ErrNotFound) {
		return nil
	}
	w.found++
	return err
}

func (w *worker) scan() error {
	n := 0
	return w.db.Scan(w.key(w.r.IntN(w.c.Keys), ""), nil, func(_, _ []byte) error {
		w.found++
		if n++; n == 100 {
			return stratakeep.ErrStop
		}
		return nil
	})
}

// Run puts the load on the store. It ends early if ctx does, and tells
// progress now and then how many operations are done.
func Run(ctx context.Context, db *stratakeep.DB, c Config, progress func(done int)) (Result, error) {
	if err := c.Check(); err != nil {
		return Result{}, err
	}
	load, _ := Find(c.Workload)
	before := db.Stats()
	var (
		next   atomic.Int64
		wg     sync.WaitGroup
		mu     sync.Mutex
		times  measure.Histogram
		found  int64
		failed error
	)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	start := time.Now()
	for id := range c.Workers {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(c.Seed, uint64(id)))                                                                        //nolint:gosec // a load needs no secret numbers
			w := &worker{db: db, c: c, r: r, zipf: rand.NewZipf(r, 1.1, 10, uint64(c.Keys-1)), value: make([]byte, c.ValueBytes)} //nolint:gosec // checked before
			var err error
			for i := int(next.Add(1)) - 1; i < c.Ops && ctx.Err() == nil && err == nil; i = int(next.Add(1)) - 1 {
				at := measure.Clock()
				err = load.do(w, i)
				w.times.Add(measure.Clock() - at)
			}
			mu.Lock()
			defer mu.Unlock()
			times.Merge(&w.times)
			found += w.found
			if err != nil {
				failed = errors.Join(failed, err)
				cancel()
			}
		})
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for running := true; running; {
		select {
		case <-done:
			running = false
		case <-tick.C:
			if progress != nil {
				progress(min(int(next.Load()), c.Ops))
			}
		}
	}
	res := Result{Config: c, Took: time.Since(start), Summary: times.Summary(), Found: found}
	res.Ops = int(times.Count()) //nolint:gosec // a count
	res.PerSec = float64(res.Ops) / max(res.Took.Seconds(), 1e-9)
	res.compare(before, db.Stats())
	return res, failed
}

func (r *Result) compare(a, b stratakeep.Stats) {
	if user := b.UserBytes - a.UserBytes; user > 0 {
		r.WriteAmp = float64(b.LogBytes+b.FlushBytes+b.MergeOut-a.LogBytes-a.FlushBytes-a.MergeOut) / float64(user)
	}
	if gets := float64(b.Gets - a.Gets); gets > 0 {
		r.Tables = float64(b.Asked-a.Asked) / gets
		r.Blocks = float64(b.Asked-a.Asked-b.Filtered+a.Filtered) / gets
	}
	r.Stalled = b.Stalled - a.Stalled
}
