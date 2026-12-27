package merge

import (
	"bytes"
	"slices"
	"sort"

	"github.com/betulaydurmuss/stratakeep/internal/key"
)

// Keeper decides which versions a rewrite of tables has to keep. A version
// can go if nobody sees it: neither now nor in one of the snapshots.
type Keeper struct {
	// views are the sequence numbers at which somebody may read, upwards.
	views []uint64
	older func(user []byte) bool
	last  []byte
	some  bool
	view  int
}

// NewKeeper keeps what is visible at any of the views. The function older
// tells whether there may be older versions of a key outside of the rewrite;
// only if not, a deletion can go as well.
func NewKeeper(views []uint64, older func(user []byte) bool) *Keeper {
	views = slices.Clone(views)
	slices.Sort(views)
	return &Keeper{views: slices.Compact(views), older: older}
}

// Keep is asked for every version in order.
func (k *Keeper) Keep(ikey []byte) bool {
	user, seq := key.User(ikey), key.Seq(ikey)
	view := sort.Search(len(k.views), func(i int) bool { return k.views[i] >= seq })
	if k.some && bytes.Equal(user, k.last) {
		if view == k.view {
			return false // a newer one hides it from the same views
		}
	} else {
		k.last, k.some = append(k.last[:0], user...), true
	}
	k.view = view
	return key.KindOf(ikey) != key.Delete || view > 0 || k.older(user)
}
