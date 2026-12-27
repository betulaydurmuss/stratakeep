package demo

import (
	"context"
	"testing"
	"time"

	"github.com/betulaydurmuss/stratakeep"
)

func TestOpen(t *testing.T) {
	for _, s := range []string{stratakeep.Leveled, stratakeep.Tiered} {
		db, sys, err := Open(s)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Settle(); err != nil {
			t.Fatal(err)
		}
		st := db.Stats()
		deepest := 0
		for _, l := range st.Levels {
			if len(l.Runs) > 0 {
				deepest = l.Level
			}
		}
		if deepest < 2 || st.Tables() < 5 {
			t.Errorf("%s: %d tables down to level %d", s, st.Tables(), deepest)
		}
		if names, _ := sys.List(Dir); len(names) < 5 {
			t.Error(names)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		Live(ctx, db)
		cancel()
		if db.Stats().Seq == st.Seq {
			t.Error("nothing was written")
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
