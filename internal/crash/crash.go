// Package crash lets the power go out while a store works, at every single
// change to its files, and looks at what is left.
package crash

import (
	"errors"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"path"
	"sync"
	"sync/atomic"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Config of a run.
type Config struct {
	Strategy string `json:"strategy"`
	// NoSync is that of the store.
	NoSync bool `json:"no_sync"`
	// Writes is the number of batches that are written.
	Writes int `json:"writes"`
	// Kind lets the disk keep all that was not synced to chance, instead of
	// losing it.
	Kind bool   `json:"kind"`
	Seed uint64 `json:"seed"`
}

// Point is one moment at which the power went out.
type Point struct {
	// Op is what was about to be done to File.
	Op   string `json:"op"`
	File string `json:"file"`
	// Acked is the number of batches whose write had returned, and Kept
	// that of the batches that were there after opening the store again.
	Acked int `json:"acked"`
	Kept  int `json:"kept"`
	// Error is set if the store did not open, or has something that it
	// never had before.
	Error string `json:"error,omitempty"`
}

// Lost is the number of batches that were gone though the write had returned.
func (p Point) Lost() int { return max(p.Acked-p.Kept, 0) }

// Report of a run.
type Report struct {
	Config
	Points []Point `json:"points"`
}

// Broken counts the points with an error, and Lost those that lost a write.
func (r *Report) Broken() (n int) {
	for _, p := range r.Points {
		if p.Error != "" {
			n++
		}
	}
	return n
}

// Losses counts the points at which writes were lost, and the most that were.
func (r *Report) Losses() (points, most int) {
	for _, p := range r.Points {
		if n := p.Lost(); n > 0 {
			points, most = points+1, max(most, n)
		}
	}
	return points, most
}

// OK reports whether the store kept what it promises.
func (r *Report) OK() bool {
	lost, _ := r.Losses()
	return r.Broken() == 0 && (lost == 0 || r.NoSync)
}

func options(c Config) *stratakeep.Options {
	return &stratakeep.Options{
		MemtableBytes: 2000, TableBytes: 1200, BlockBytes: 256, LevelBytes: 3000, Growth: 3, Runs: 2,
		Strategy: c.Strategy, NoSync: c.NoSync, CacheBytes: -1,
	}
}

// print is a number for all of the content of a store. It does not depend on
// the order, and changes with every write.
type print uint64

func entry(k, v []byte) print {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%d %s%s", len(k), k, v)
	return print(h.Sum64())
}

type image struct {
	Point
	files  *vfs.Mem
	chance uint64
}

// Run writes to a store in memory, takes an image of the disk at every
// change, and opens all of them.
func Run(c Config) (Report, error) {
	if c.Writes <= 0 || c.Writes > 5000 {
		return Report{}, errors.New("writes: want 1 to 5000")
	}
	var (
		mu     sync.Mutex
		images []image
		acked  atomic.Int64
	)
	sys := vfs.NewMem()
	chance := rand.New(rand.NewPCG(c.Seed, 7)) //nolint:gosec // repeatable on purpose
	sys.Hook = func(op, name string) error {
		mu.Lock()
		defer mu.Unlock()
		p := Point{Op: op, File: path.Base(name), Acked: int(acked.Load())}
		var r *rand.Rand
		if c.Kind {
			r = chance
		}
		images = append(images, image{p, sys.Crash(r), chance.Uint64()})
		return nil
	}
	db, err := stratakeep.OpenOn(sys, "d", options(c))
	if err != nil {
		return Report{}, err
	}
	states, err := work(db, c, &acked)
	if err = errors.Join(err, db.Close()); err != nil {
		return Report{}, err
	}
	report := Report{Config: c, Points: make([]Point, len(images))}
	var wg sync.WaitGroup
	next := atomic.Int64{}
	for range 4 {
		wg.Go(func() {
			for i := next.Add(1) - 1; int(i) < len(images); i = next.Add(1) - 1 {
				report.Points[i] = images[i].look(c, states)
			}
		})
	}
	wg.Wait()
	return report, nil
}

// work writes batches and returns the prints of the contents after each.
func work(db *stratakeep.DB, c Config, acked *atomic.Int64) (map[print]int, error) {
	r := rand.New(rand.NewPCG(c.Seed, 11)) //nolint:gosec // repeatable on purpose
	have := map[string][]byte{}
	sum := print(0)
	states := map[print]int{0: 0}
	for i := range c.Writes {
		var b stratakeep.Batch
		for range 1 + r.IntN(4) {
			k := fmt.Sprintf("key%03d", r.IntN(60))
			if old, ok := have[k]; ok {
				sum -= entry([]byte(k), old)
				delete(have, k)
			}
			if r.IntN(4) == 0 {
				b.Delete([]byte(k))
				continue
			}
			v := fmt.Appendf(nil, "%d of batch %d", r.Uint64(), i)
			have[k] = v
			sum += entry([]byte(k), v)
			b.Put([]byte(k), v)
		}
		// So that no two states are the same.
		n := fmt.Appendf(nil, "%d", i+1)
		if i > 0 {
			sum -= entry([]byte("count"), fmt.Appendf(nil, "%d", i))
		}
		sum += entry([]byte("count"), n)
		b.Put([]byte("count"), n)
		states[sum] = i + 1
		if err := db.Write(&b); err != nil {
			return nil, err
		}
		acked.Store(int64(i + 1))
	}
	return states, nil
}

// look opens an image and compares it with the states that there ever were.
func (im image) look(c Config, states map[print]int) Point {
	p := im.Point
	fail := func(format string, args ...any) Point {
		p.Error = fmt.Sprintf(format, args...)
		return p
	}
	// The power may go out again while the store is being opened.
	r, n := rand.New(rand.NewPCG(im.chance, 1)), 0 //nolint:gosec // repeatable on purpose
	stop := r.IntN(12)
	var (
		mu    sync.Mutex
		again *vfs.Mem
	)
	im.files.Hook = func(string, string) error {
		mu.Lock()
		defer mu.Unlock()
		if n++; n == stop {
			again = im.files.Crash(r)
		}
		return nil
	}
	kept, err := contents(im.files, c, states)
	if err != nil {
		return fail("%v", err)
	}
	p.Kept = kept
	if again == nil {
		return p
	}
	if twice, err := contents(again, c, states); err != nil || twice != kept {
		return fail("after a second crash: %d batches instead of %d, %v", twice, kept, err)
	}
	return p
}

func contents(sys *vfs.Mem, c Config, states map[print]int) (int, error) {
	db, err := stratakeep.OpenOn(sys, "d", options(c))
	if err != nil {
		return 0, err
	}
	sum := print(0)
	err = db.Scan(nil, nil, func(k, v []byte) error { sum += entry(k, v); return nil })
	if err = errors.Join(err, db.Close()); err != nil {
		return 0, err
	}
	n, ok := states[sum]
	if !ok {
		return 0, errors.New("the content is one that the store never had")
	}
	return n, nil
}
