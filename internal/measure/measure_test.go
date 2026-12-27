package measure

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func TestBuckets(t *testing.T) {
	last := -1
	for _, d := range []time.Duration{0, 1, 31, 32, 33, 63, 64, 1000, 12345678, time.Hour, math.MaxInt64} {
		b := bucket(d)
		if b <= last || b >= buckets {
			t.Error(d, "is in bucket", b, "after", last)
		}
		last = b
		if off := math.Abs(float64(value(b)-d)) / float64(max(d, 1)); off > 0.032 {
			t.Errorf("%d becomes %d", d, value(b))
		}
	}
	if bucket(-5) != 0 {
		t.Error("a clock that went back")
	}
}

func TestQuantiles(t *testing.T) {
	var a, b Histogram
	var all []time.Duration
	for i := range 20000 {
		d := time.Duration(math.Exp(rand.Float64()*15) * 100)
		all = append(all, d)
		if i%2 == 0 {
			a.Add(d)
		} else {
			b.Add(d)
		}
	}
	a.Merge(&b)
	slices.Sort(all)
	s := a.Summary()
	for _, c := range []struct {
		q   float64
		got time.Duration
	}{{.5, s.P50}, {.95, s.P95}, {.99, s.P99}, {1, s.Max}} {
		want := all[int(c.q*float64(len(all)-1))]
		if off := math.Abs(float64(c.got-want)) / float64(want); off > 0.05 {
			t.Errorf("%v: %v, want %v", c.q, c.got, want)
		}
	}
	if a.Count() != 20000 || s.Mean < s.P50 || (&Histogram{}).Summary() != (Summary{}) || (&Histogram{}).Quantile(.5) != 0 {
		t.Errorf("%+v", s)
	}
}

func TestClock(t *testing.T) {
	first := Clock()
	steps := 0
	for last := first; steps < 100; {
		if now := Clock(); now > last {
			last = now
			steps++
		} else if now < last {
			t.Fatal("went back")
		}
	}
	if d := Clock() - first; d > 20*time.Millisecond {
		t.Error("100 steps took", d)
	}
	first = Clock()
	time.Sleep(30 * time.Millisecond)
	if d := Clock() - first; d < 25*time.Millisecond || d > 5*time.Second {
		t.Error("30 ms took", d)
	}
}
