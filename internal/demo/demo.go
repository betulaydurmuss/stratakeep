// Package demo fills a store in memory with the samples of a drilling crew.
package demo

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Dir is where the store is in its file system.
const Dir = "demo"

var (
	sites = []string{"dry-creek", "east-quarry", "far-ridge", "mill-hill", "north-face", "old-harbour", "red-bluff", "south-field"}
	rocks = []string{"basalt", "chalk", "clay", "flint", "gneiss", "granite", "limestone", "marl", "sandstone", "shale", "slate", "tuff"}
)

// Options make a store of a few hundred kilobytes show all of its levels.
func Options(strategy string) *stratakeep.Options {
	return &stratakeep.Options{
		MemtableBytes: 24 << 10, TableBytes: 16 << 10, BlockBytes: 1 << 10, CacheBytes: 96 << 10,
		LevelBytes: 48 << 10, Growth: 4, Runs: 3, Strategy: strategy, NoSync: true,
	}
}

// key names a sample by its site, hole and depth.
func key(r *rand.Rand) []byte {
	return fmt.Appendf(nil, "%s/hole-%02d/%04d", sites[r.IntN(len(sites))], 1+r.IntN(12), 5*(1+r.IntN(80)))
}

func value(r *rand.Rand) []byte {
	return fmt.Appendf(nil, `{"rock":%q,"density":%.2f,"wet":%t,"note":"box %d, tray %d"}`, rocks[r.IntN(len(rocks))], 1.6+r.Float64()*1.5, r.IntN(3) == 0, 1+r.IntN(90), 1+r.IntN(12))
}

// Open returns a store with samples in it, and the file system that it is in.
func Open(strategy string) (*stratakeep.DB, *vfs.Mem, error) {
	sys := vfs.NewMem()
	db, err := stratakeep.OpenOn(sys, Dir, Options(strategy))
	if err != nil {
		return nil, nil, err
	}
	r := rand.New(rand.NewPCG(19, 8778)) //nolint:gosec // the same samples each time
	for range 9000 {
		if err := write(db, r); err != nil {
			return nil, nil, err
		}
	}
	return db, sys, nil
}

func write(db *stratakeep.DB, r *rand.Rand) error {
	if r.IntN(12) == 0 {
		return db.Delete(key(r))
	}
	return db.Put(key(r), value(r))
}

// Live goes on writing a few samples per second until ctx ends, so that there
// is something to see.
func Live(ctx context.Context, db *stratakeep.DB) {
	r := rand.New(rand.NewPCG(uint64(time.Now().UnixNano()), 1)) //nolint:gosec // samples are no secret
	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if write(db, r) != nil {
				return
			}
		}
	}
}
