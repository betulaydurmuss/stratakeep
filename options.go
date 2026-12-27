package stratakeep

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/betulaydurmuss/stratakeep/internal/levels"
)

// The strategies for merging tables. Leveled keeps reads and the space on
// the disk small; Tiered writes every entry less often.
const (
	Leveled = levels.Leveled
	Tiered  = levels.Tiered
)

// Limits for a single write.
const (
	MaxKey   = 1 << 16
	MaxValue = 1 << 28
	MaxBatch = 1 << 29
)

// Options of a store. The zero value of a field stands for its default, so
// nil is fine, too. They may differ from one Open to the next.
type Options struct {
	// MemtableBytes is how much is collected in memory before it becomes a
	// table (4 MiB).
	MemtableBytes int64
	// TableBytes is the size at which a table is closed (4 MiB).
	TableBytes int64
	// BlockBytes is the size of the pieces that are read at once (4 KiB).
	BlockBytes int
	// CacheBytes is the size of the cache for such pieces (32 MiB, none if
	// negative).
	CacheBytes int64
	// FilterBits is the number of bits per key in the filters (10, none if
	// negative).
	FilterBits int
	// Compress packs the pieces with DEFLATE.
	Compress bool

	// Strategy is Leveled (the default) or Tiered.
	Strategy string
	// Runs is the number of runs at which a level is merged (4).
	Runs int
	// LevelBytes is the size of level 1 (16 MiB). Every level below may be
	// Growth (10) times as large as the one above.
	LevelBytes int64
	Growth     int

	// NoSync lets writes return before they are on the disk. A crash of the
	// program loses nothing, one of the machine may lose the last writes,
	// but never one from the middle.
	NoSync bool
	// ReadOnly refuses writes and leaves every file as it is.
	ReadOnly bool
	// MustExist keeps Open from making a new store.
	MustExist bool
	// Log gets flushes and merges at the level debug.
	Log *slog.Logger
}

func or[T int | int64](v *T, def T) {
	if *v == 0 {
		*v = def
	}
}

func (o *Options) fill() (Options, error) {
	var opt Options
	if o != nil {
		opt = *o
	}
	or(&opt.MemtableBytes, 4<<20)
	or(&opt.TableBytes, 4<<20)
	or(&opt.BlockBytes, 4<<10)
	or(&opt.CacheBytes, 32<<20)
	or(&opt.FilterBits, 10)
	or(&opt.Runs, 4)
	or(&opt.LevelBytes, 16<<20)
	or(&opt.Growth, 10)
	if opt.Strategy == "" {
		opt.Strategy = Leveled
	}
	opt.FilterBits = max(opt.FilterBits, 0)
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	switch {
	case !slices.Contains(levels.Strategies, opt.Strategy):
		return opt, fmt.Errorf("strategy %q: want leveled or tiered", opt.Strategy)
	case opt.MemtableBytes < 0 || opt.TableBytes < 0 || opt.BlockBytes < 0 || opt.LevelBytes < 0:
		return opt, errors.New("a size below 0")
	case opt.BlockBytes > 1<<24:
		return opt, errors.New("blocks of more than 16 MiB")
	case opt.Runs < 2 || opt.Growth < 2:
		return opt, errors.New("runs and growth have to be 2 or more")
	case opt.FilterBits > 40:
		return opt, errors.New("more than 40 bits per key")
	}
	return opt, nil
}

func (o *Options) levels() levels.Config {
	return levels.Config{Strategy: o.Strategy, Runs: o.Runs, Base: o.LevelBytes, Growth: o.Growth}
}
