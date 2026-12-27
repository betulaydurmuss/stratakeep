package stratakeep

import (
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
	if s := memory(t, nil).Stats(); s.Bytes() != 0 || new(Stats).WriteAmplification() != 0 {
		t.Error("an empty store")
	}
}
