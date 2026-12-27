// Package table writes and reads sorted tables, the files that hold the
// entries for good. A table is a row of blocks; behind them stand a filter,
// an index with the place of every block, the properties and a footer. Every
// one of them has a checksum.
package table

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/betulaydurmuss/stratakeep/internal/record"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// ErrCorrupt is wrapped by every error about the content of a table.
var ErrCorrupt = errors.New("corrupt table")

const (
	magic      = "strata\x00\x01"
	footerSize = 3*12 + 4 + 8
	trailSize  = 5 // kind and checksum
	// maxBlock limits what a block may claim to unpack to.
	maxBlock = 1 << 30
)

// The kinds of blocks.
const (
	plain   = 0
	flated  = 1
	restart = 16 // every so many keys one is written in full
)

// Handle is the place of a block.
type Handle struct {
	Offset uint64 `json:"offset"`
	Size   uint32 `json:"size"`
}

func (h Handle) append(b []byte) []byte {
	return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint64(b, h.Offset), h.Size)
}

func handle(b []byte) Handle {
	return Handle{binary.LittleEndian.Uint64(b), binary.LittleEndian.Uint32(b[8:])}
}

func corrupt(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrCorrupt, fmt.Sprintf(format, args...))
}

// Props say what is in a table.
type Props struct {
	Entries uint64 `json:"entries"`
	Deletes uint64 `json:"deletes"`
	Blocks  int    `json:"blocks"`
	// KeyBytes and ValueBytes are the sizes before packing, DataBytes the
	// size of the blocks.
	KeyBytes   int64  `json:"key_bytes"`
	ValueBytes int64  `json:"value_bytes"`
	DataBytes  int64  `json:"data_bytes"`
	IndexBytes int64  `json:"index_bytes"`
	FilterBits int    `json:"filter_bits"`
	Compressed int    `json:"compressed_blocks"`
	MinSeq     uint64 `json:"min_seq"`
	MaxSeq     uint64 `json:"max_seq"`
	// Min and Max are the first and the last key of the user.
	Min []byte `json:"min"`
	Max []byte `json:"max"`
}

func footer(filter, index, props Handle) []byte {
	b := props.append(index.append(filter.append(nil)))
	b = binary.LittleEndian.AppendUint32(b, record.Sum(b))
	return append(b, magic...)
}

func readFooter(f vfs.File) (filter, index, props Handle, size int64, err error) {
	if size, err = f.Size(); err != nil {
		return
	}
	if size < footerSize {
		err = corrupt("only %d bytes", size)
		return
	}
	b := make([]byte, footerSize)
	if _, err = f.ReadAt(b, size-footerSize); err != nil && !errors.Is(err, io.EOF) {
		return
	}
	err = nil
	switch {
	case string(b[40:]) != magic:
		err = corrupt("no table, or its end is missing")
	case binary.LittleEndian.Uint32(b[36:]) != record.Sum(b[:36]):
		err = corrupt("checksum of the footer")
	}
	return handle(b), handle(b[12:]), handle(b[24:]), size, err
}

// open checks a block with its trailer and unpacks it.
func open(b []byte) ([]byte, error) {
	data, trail := b[:len(b)-trailSize:len(b)-trailSize], b[len(b)-trailSize:]
	if record.Sum(data, trail[:1]) != binary.LittleEndian.Uint32(trail[1:]) {
		return nil, corrupt("checksum of a block")
	}
	switch trail[0] {
	case plain:
		return data, nil
	case flated:
		size, n := binary.Uvarint(data)
		if n <= 0 || size > maxBlock {
			return nil, corrupt("size of a packed block")
		}
		var out bytes.Buffer
		if _, err := io.Copy(&out, io.LimitReader(flate.NewReader(bytes.NewReader(data[n:])), int64(size)+1)); err != nil { //nolint:gosec // at most maxBlock
			return nil, corrupt("packed block: %v", err)
		}
		if uint64(out.Len()) != size { //nolint:gosec // not negative
			return nil, corrupt("packed block has another size")
		}
		return out.Bytes(), nil
	}
	return nil, corrupt("block of kind %d", trail[0])
}
