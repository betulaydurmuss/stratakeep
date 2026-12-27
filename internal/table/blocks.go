package table

import (
	"bytes"
	"fmt"

	"github.com/betulaydurmuss/stratakeep/internal/block"
	"github.com/betulaydurmuss/stratakeep/internal/bloom"
	"github.com/betulaydurmuss/stratakeep/internal/key"
)

// BlockInfo describes one block.
type BlockInfo struct {
	Handle
	Entries  int    `json:"entries"`
	Unpacked int    `json:"unpacked"`
	First    []byte `json:"first"`
	// Err is set if the block cannot be read.
	Err string `json:"error,omitempty"`
}

// Blocks reads every block, and goes on after bad ones. If each is not nil
// it gets the entries of the good ones.
func (r *Reader) Blocks(each func(k, value []byte) error) ([]BlockInfo, error) {
	index, err := block.NewIter(r.index)
	if err != nil {
		return nil, corrupt("index: %v", err)
	}
	var list []BlockInfo
	for index.First(); index.Valid(); index.Next() {
		if len(index.Value()) != 12 {
			return list, corrupt("index")
		}
		info := BlockInfo{Handle: handle(index.Value())}
		b, err := r.read(info.Handle)
		if err != nil {
			info.Err = err.Error()
			list = append(list, info)
			continue
		}
		info.Unpacked = len(b)
		it, err := block.NewIter(b)
		if err == nil {
			for it.First(); it.Valid(); it.Next() {
				if info.Entries == 0 {
					info.First = key.User(it.Key())
				}
				info.Entries++
				if each != nil {
					if err := each(it.Key(), it.Value()); err != nil {
						return list, err
					}
				}
			}
			err = it.Err()
		}
		if err != nil {
			info.Err = err.Error()
		}
		list = append(list, info)
	}
	if index.Err() != nil {
		return list, corrupt("index: %v", index.Err())
	}
	return list, nil
}

// Verify reads the whole table and returns what is wrong with it.
func (r *Reader) Verify() []string {
	var wrong []string
	say := func(s string) {
		if len(wrong) == 0 || wrong[len(wrong)-1] != s {
			wrong = append(wrong, s)
		}
	}
	var last []byte
	var n, deletes uint64
	p := r.props
	list, err := r.Blocks(func(k, _ []byte) error {
		if last != nil && key.Compare(last, k) >= 0 {
			say("keys out of order")
		}
		if !r.MayHave(bloom.Hash(key.User(k))) {
			say("the filter hides a key")
		}
		if u := key.User(k); bytes.Compare(u, p.Min) < 0 || bytes.Compare(u, p.Max) > 0 {
			say("a key outside the range of the table")
		}
		if s := key.Seq(k); s < p.MinSeq || s > p.MaxSeq {
			say("a sequence number outside the range of the table")
		}
		n++
		if key.KindOf(k) == key.Delete {
			deletes++
		}
		last = k
		return nil
	})
	if err != nil {
		say(err.Error())
	}
	bad := false
	for _, b := range list {
		if b.Err != "" {
			wrong, bad = append(wrong, fmt.Sprintf("block at %d: %s", b.Offset, b.Err)), true
		}
	}
	if !bad && (n != p.Entries || deletes != p.Deletes || len(list) != p.Blocks) {
		say("the properties count something else than is there")
	}
	return wrong
}
