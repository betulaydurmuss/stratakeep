package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/bench"
	"github.com/betulaydurmuss/stratakeep/internal/crash"
	"github.com/betulaydurmuss/stratakeep/internal/report"
)

func init() {
	register(command{"bench", "measure how fast a store is here", benchCmd})
	register(command{"crash", "let the power go out at every step and look at what is left", crashCmd})
}

func benchCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("bench", stderr, "[LOAD...]")
	var names []string
	for _, w := range bench.Workloads {
		names = append(names, w.Name)
	}
	dir := fs.String("dir", "", "directory for the store, which has to be new (default: a temporary one)")
	c := bench.Config{}
	fs.IntVar(&c.Ops, "ops", 100000, "operations of each load")
	fs.IntVar(&c.Keys, "keys", 100000, "number of different keys")
	fs.IntVar(&c.ValueBytes, "value", 100, "bytes of a value")
	fs.IntVar(&c.Workers, "workers", 4, "goroutines at the same time")
	fs.Uint64Var(&c.Seed, "seed", 1, "start of the random numbers")
	noSync := fs.Bool("no-sync", false, "do not wait for the disk after every write")
	opt := fs.store()
	format := fs.format()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := report.CheckFormat(*format); err != nil {
		return err
	}
	loads := fs.args
	if len(loads) == 0 {
		loads = []string{"random", "read", "miss", "hot", "scan", "mixed"}
	}
	for _, l := range loads {
		c.Workload = l
		if err := c.Check(); err != nil {
			return fmt.Errorf("%w (loads: %s)", err, strings.Join(names, ", "))
		}
	}
	if *dir == "" {
		tmp, err := os.MkdirTemp("", "stratakeep-bench-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		*dir = tmp
	} else if list, err := os.ReadDir(*dir); err == nil && len(list) > 0 {
		return fmt.Errorf("%s is not empty", *dir)
	}
	opt.NoSync = *noSync
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, err := stratakeep.Open(*dir, opt)
	return with(db, err, func(db *stratakeep.DB) error {
		if w, _ := bench.Find(loads[0]); w.Reads {
			fill := c
			fill.Workload, fill.Ops = "fill", c.Keys
			if _, err := bench.Run(ctx, db, fill, nil); err != nil {
				return err
			}
		}
		var list []bench.Result
		for _, l := range loads {
			// Whatever the last load left to do does not count for this one.
			if err := db.Settle(); err != nil {
				return err
			}
			c.Workload = l
			last := time.Now()
			r, err := bench.Run(ctx, db, c, func(done int) {
				if time.Since(last) > 2*time.Second {
					last = time.Now()
					fmt.Fprintf(stderr, "%s: %d of %d\n", l, done, c.Ops)
				}
			})
			if err != nil {
				return err
			}
			list = append(list, r)
			if ctx.Err() != nil {
				break
			}
		}
		return report.Bench(stdout, *format, list)
	})
}

func crashCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("crash", stderr, "")
	c := crash.Config{}
	fs.IntVar(&c.Writes, "writes", 200, "batches to write")
	fs.StringVar(&c.Strategy, "strategy", stratakeep.Leveled, "how tables are merged: leveled or tiered")
	fs.BoolVar(&c.NoSync, "no-sync", false, "do not wait for the disk after every write")
	fs.BoolVar(&c.Kind, "kind", false, "let chance keep parts of what was not synced")
	fs.Uint64Var(&c.Seed, "seed", 1, "start of the random numbers")
	format := fs.format()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(0, 0), report.CheckFormat(*format)); err != nil {
		return err
	}
	r, err := crash.Run(c)
	if err != nil {
		return err
	}
	if err := report.Crash(stdout, *format, &r); err != nil {
		return err
	}
	if !r.OK() {
		return errFailed
	}
	return nil
}
