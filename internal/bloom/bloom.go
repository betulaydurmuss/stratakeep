// Package bloom tells that a key is not in a table without reading the
// table. It is never wrong about that; now and then it says of a key that is
// not there that it could be.
package bloom

import (
	"math"
	"math/bits"
)

// Hash of a key. It is part of the file format.
func Hash(k []byte) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range k {
		h = (h ^ uint64(c)) * 1099511628211
	}
	// The bits of FNV are not mixed well enough for short keys.
	h = (h ^ h>>30) * 0xbf58476d1ce4e5b9
	h = (h ^ h>>27) * 0x94d049bb133111eb
	return h ^ h>>31
}

// Build returns a filter for keys with these hashes: the bits, and in the
// last byte how many of them belong to one key.
func Build(hashes []uint64, bitsPerKey int) []byte {
	if bitsPerKey <= 0 || len(hashes) == 0 {
		return nil
	}
	size := max(len(hashes)*bitsPerKey, 64)
	filter := make([]byte, (size+7)/8+1)
	probes := min(max(int(math.Round(float64(bitsPerKey)*math.Ln2)), 1), 30)
	filter[len(filter)-1] = byte(probes)
	n := uint64(len(filter)-1) * 8 //nolint:gosec // never negative
	for _, h := range hashes {
		step := bits.RotateLeft64(h, 32) | 1
		for range probes {
			at := place(h, n)
			filter[at/8] |= 1 << (at % 8)
			h += step
		}
	}
	return filter
}

// place maps a hash to 0..n-1 without a division.
func place(h, n uint64) uint64 {
	hi, _ := bits.Mul64(h, n)
	return hi
}

// Has reports whether the key with this hash could be there. A filter that
// makes no sense says yes.
func Has(filter []byte, h uint64) bool {
	if len(filter) < 2 {
		return true
	}
	probes, n := int(filter[len(filter)-1]), uint64(len(filter)-1)*8 //nolint:gosec // never negative
	if probes == 0 || probes > 30 {
		return true
	}
	step := bits.RotateLeft64(h, 32) | 1
	for range probes {
		at := place(h, n)
		if filter[at/8]&(1<<(at%8)) == 0 {
			return false
		}
		h += step
	}
	return true
}

// Rate is how often a filter is expected to be wrong about a missing key.
func Rate(bitsPerKey int) float64 {
	if bitsPerKey <= 0 {
		return 1
	}
	k := math.Round(float64(bitsPerKey) * math.Ln2)
	return math.Pow(1-math.Exp(-k/float64(bitsPerKey)), k)
}
