package crash

import (
	"testing"

	"github.com/betulaydurmuss/stratakeep"
)

func TestCrash(t *testing.T) {
	for _, c := range []Config{
		{Strategy: stratakeep.Leveled}, {Strategy: stratakeep.Leveled, Kind: true},
		{Strategy: stratakeep.Tiered, Kind: true},
		{Strategy: stratakeep.Leveled, NoSync: true}, {Strategy: stratakeep.Tiered, NoSync: true, Kind: true},
	} {
		c.Writes = 150
		for seed := range uint64(2) {
			c.Seed = seed
			r, err := Run(c)
			if err != nil {
				t.Fatal(err)
			}
			ops := map[string]int{}
			for i, p := range r.Points {
				ops[p.Op]++
				if p.Error != "" {
					t.Errorf("%+v: crash %d, %s %s: %s", c, i, p.Op, p.File, p.Error)
				}
				if p.Lost() > 0 && !c.NoSync {
					t.Errorf("%+v: crash %d, %s %s: lost %d writes", c, i, p.Op, p.File, p.Lost())
				}
			}
			if !r.OK() && !t.Failed() {
				t.Error("not ok")
			}
			for _, op := range []string{"write", "sync", "create", "rename", "remove", "syncdir"} {
				if ops[op] == 0 {
					t.Error("never crashed at", op)
				}
			}
			lost, most := r.Losses()
			if c.NoSync && (lost == 0 || most == 0) {
				t.Error("without sync nothing was lost: the test does not see what it should")
			}
		}
	}
	if _, err := Run(Config{}); err == nil {
		t.Error("ran without writes")
	}
}
