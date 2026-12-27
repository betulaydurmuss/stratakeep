package vfs

import (
	"math/rand/v2"
	"slices"
)

// Crash returns what is on the disk after the power went out now. What was
// synced is there. Of the rest nothing is if r is nil; otherwise chance has
// it how much of every file and how many of the changed names made it. The
// end of a file may even have grown without its content.
func (m *Mem) Crash(r *rand.Rand) *Mem {
	m.mu.Lock()
	defer m.mu.Unlock()
	after := NewMem()
	names := map[string]*node{}
	for name, n := range m.kept {
		names[name] = n
	}
	if r != nil {
		for _, c := range m.pending[:r.IntN(len(m.pending)+1)] {
			m.apply(names, c)
		}
	}
	// In order, for the same chance to have the same result.
	for _, name := range sortedNames(names) {
		n := names[name]
		data := slices.Clone(n.data[:n.synced])
		if rest := n.data[n.synced:]; r != nil && len(rest) > 0 {
			written := r.IntN(len(rest) + 1)
			data = append(data, rest[:written]...)
			if r.IntN(3) == 0 {
				data = append(data, make([]byte, r.IntN(len(rest)-written+1))...)
			}
		}
		after.names[name] = &node{data, len(data)}
		after.kept[name] = after.names[name]
	}
	return after
}

func sortedNames(names map[string]*node) []string {
	list := make([]string, 0, len(names))
	for name := range names {
		list = append(list, name)
	}
	slices.Sort(list)
	return list
}
