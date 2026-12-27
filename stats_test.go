package stratakeep

import (
	"slices"
	"testing"
)

func TestStats(t *testing.T) {
	db := memory(t, tiny(Leveled))
	for i := range 1000 {
		ok(t, db.Put([]byte(name(i%200)), make([]byte, 30)))
	}
	for i := range 400 {
		_, _ = db.Get([]byte(name(i)))
	}
	ok(t, db.Settle())
	s := db.Stats()
	if s.Writes != 1000 || s.Seq != 1000 || s.Gets != 400 || s.Syncs != 1000 || s.Tables() == 0 || s.Bytes() == 0 || s.Failed != "" {
		t.Errorf("%+v", s)
	}
	if s.WriteAmplification() < 2 || s.LogBytes < s.UserBytes || s.FlushBytes == 0 || s.MergeOut == 0 || s.MergeIn < s.MergeOut {
		t.Errorf("bytes: %+v, amplification %.1f", s, s.WriteAmplification())
	}
	if s.Cache.Hits == 0 || s.Asked == 0 || s.Missed > s.Asked/10 {
		t.Errorf("reads: %+v", s)
	}
	for _, l := range s.Levels {
		if l.Score >= 1 {
			t.Errorf("settled, but level %d needs a merge", l.Level)
		}
	}
	events := db.Events(0)
	kinds := map[string]int{}
	for i, e := range events {
		kinds[e.Kind]++
		if e.Reason == "" || e.At.IsZero() || i > 0 && e.ID != events[i-1].ID+1 {
			t.Errorf("%+v", e)
		}
	}
	if kinds["flush"] == 0 || kinds["merge"] == 0 || len(events) > maxEvents {
		t.Error(kinds)
	}
	last := events[len(events)-1].ID
	if len(db.Events(last)) != 0 || len(db.Events(last-1)) != 1 {
		t.Error("events after the last")
	}
	if !slices.IsSortedFunc(events, func(a, b Event) int { return a.At.Compare(b.At) }) {
		t.Error("out of order")
	}
	if s := memory(t, nil).Stats(); s.Bytes() != 0 || new(Stats).WriteAmplification() != 0 {
		t.Error("an empty store")
	}
}
