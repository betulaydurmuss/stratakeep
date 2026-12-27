// Package measure collects how long things took.
package measure

import (
	"math/bits"
	"time"
)

// Every power of two has this many buckets, so a value is off by 3% at most.
const (
	fine    = 5
	buckets = (64 - fine) << fine
)

// Histogram counts durations. The zero value is empty.
type Histogram struct {
	counts [buckets]uint64
	n      uint64
	sum    time.Duration
	max    time.Duration
}

func bucket(d time.Duration) int {
	v := uint64(max(d, 0)) //nolint:gosec // not negative
	if v < 1<<fine {
		return int(v) //nolint:gosec // small
	}
	e := bits.Len64(v) - fine - 1
	return (e+1)<<fine + int(v>>e) - 1<<fine //nolint:gosec // below buckets
}

// value is the middle of a bucket.
func value(b int) time.Duration {
	if b < 1<<fine {
		return time.Duration(b)
	}
	e := b>>fine - 1
	return time.Duration((1<<fine+b&(1<<fine-1))<<e + 1<<e/2)
}

// Add counts one.
func (h *Histogram) Add(d time.Duration) {
	h.counts[bucket(d)]++
	h.n++
	h.sum += d
	h.max = max(h.max, d)
}

// Merge adds all of another one.
func (h *Histogram) Merge(o *Histogram) {
	for i, n := range o.counts {
		h.counts[i] += n
	}
	h.n += o.n
	h.sum += o.sum
	h.max = max(h.max, o.max)
}

// Count is the number of durations.
func (h *Histogram) Count() uint64 { return h.n }

// Quantile returns a duration that the share q of all does not exceed.
func (h *Histogram) Quantile(q float64) time.Duration {
	if h.n == 0 {
		return 0
	}
	left := uint64(q*float64(h.n) + 0.5)
	for i, n := range h.counts {
		if n >= left && n > 0 {
			return min(value(i), h.max)
		}
		left -= min(n, left)
	}
	return h.max
}

// Summary of a histogram.
type Summary struct {
	Mean time.Duration `json:"mean_ns"`
	P50  time.Duration `json:"p50_ns"`
	P95  time.Duration `json:"p95_ns"`
	P99  time.Duration `json:"p99_ns"`
	Max  time.Duration `json:"max_ns"`
}

// Summary returns the usual numbers.
func (h *Histogram) Summary() Summary {
	if h.n == 0 {
		return Summary{}
	}
	return Summary{h.sum / time.Duration(h.n), h.Quantile(.5), h.Quantile(.95), h.Quantile(.99), h.max} //nolint:gosec // a count
}
