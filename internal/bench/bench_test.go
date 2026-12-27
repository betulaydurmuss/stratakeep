package bench

import (
	"context"
	"testing"

	"github.com/betulaydurmuss/stratakeep"
)

func TestRun(t *testing.T) {
	db, err := stratakeep.OpenMemory(&stratakeep.Options{MemtableBytes: 1 << 15})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := Config{Ops: 2000, Keys: 2000, ValueBytes: 50, Workers: 3, Seed: 1}
	for _, w := range Workloads {
		c.Workload = w.Name
		r, err := Run(context.Background(), db, c, nil)
		if err != nil {
			t.Fatal(w.Name, err)
		}
		if r.Ops != 2000 || r.PerSec <= 0 || r.P50 > r.P99 || r.Max == 0 {
			t.Errorf("%s: %+v", w.Name, r)
		}
		switch w.Name {
		case "fill", "random":
			if r.WriteAmp < 1 {
				t.Errorf("%s: %+v", w.Name, r)
			}
		case "read", "hot":
			if r.Found != 2000 || r.Blocks > r.Tables {
				t.Errorf("%s: %+v", w.Name, r)
			}
		case "miss":
			if r.Found != 0 {
				t.Errorf("%s: %+v", w.Name, r)
			}
		case "scan":
			if r.Found < 100000 {
				t.Errorf("%s: %+v", w.Name, r)
			}
		}
	}
}

func TestRunStops(t *testing.T) {
	db, _ := stratakeep.OpenMemory(nil)
	c := Config{Workload: "fill", Ops: 1 << 30, Keys: 1, Workers: 2}
	ctx, cancel := context.WithCancel(context.Background())
	seen := 0
	r, err := Run(ctx, db, c, func(done int) { seen = done; cancel() })
	if err != nil || seen == 0 || r.Ops < seen/2 {
		t.Error(r.Ops, seen, err)
	}
	_ = db.Close()
	if _, err := Run(context.Background(), db, c, nil); err == nil {
		t.Error("ran on a closed store")
	}
	for _, c := range []Config{{Workload: "x", Ops: 1, Keys: 1, Workers: 1}, {Workload: "fill"}} {
		if c.Check() == nil {
			t.Errorf("took %+v", c)
		}
	}
}
