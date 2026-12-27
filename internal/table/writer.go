package table

import (
	"bufio"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/betulaydurmuss/stratakeep/internal/block"
	"github.com/betulaydurmuss/stratakeep/internal/bloom"
	"github.com/betulaydurmuss/stratakeep/internal/key"
	"github.com/betulaydurmuss/stratakeep/internal/record"
)

// Options say how a table is written.
type Options struct {
	// BlockBytes is the size a block is closed at.
	BlockBytes int
	// FilterBits is the number of bits per key in the filter, 0 for none.
	FilterBits int
	// Compress packs blocks with DEFLATE where that saves an eighth.
	Compress bool
}

// Writer writes a table. Errors stay until Finish.
type Writer struct {
	w      *bufio.Writer
	opt    Options
	block  *block.Writer
	index  *block.Writer
	hashes []uint64
	offset uint64
	last   []byte
	// open is a block that is written, but not in the index: its separator
	// depends on the key that comes next.
	open  *Handle
	props Props
	out   []byte
	pack  *flate.Writer
	err   error
}

// NewWriter starts a table.
func NewWriter(w io.Writer, opt Options) *Writer {
	return &Writer{w: bufio.NewWriterSize(w, 128<<10), opt: opt, block: block.NewWriter(restart), index: block.NewWriter(1)}
}

// ErrOrder is returned if the keys do not come in order.
var ErrOrder = errors.New("keys of a table out of order")

// Add appends an entry.
func (w *Writer) Add(k, value []byte) error {
	if w.err != nil {
		return w.err
	}
	p := &w.props
	fresh := p.Entries == 0
	if !fresh {
		if key.Compare(w.last, k) >= 0 {
			w.err = ErrOrder
			return w.err
		}
		fresh = !bytes.Equal(key.User(w.last), key.User(k))
	}
	if w.open != nil {
		w.index.Add(key.Separator(w.last, k), w.open.append(nil))
		w.open = nil
	}
	if fresh && w.opt.FilterBits > 0 {
		w.hashes = append(w.hashes, bloom.Hash(key.User(k)))
	}
	seq := key.Seq(k)
	if p.Entries == 0 {
		p.Min, p.MinSeq = bytes.Clone(key.User(k)), seq
	}
	p.MinSeq, p.MaxSeq = min(p.MinSeq, seq), max(p.MaxSeq, seq)
	p.Entries++
	if key.KindOf(k) == key.Delete {
		p.Deletes++
	}
	p.KeyBytes += int64(len(key.User(k)))
	p.ValueBytes += int64(len(value))
	w.block.Add(k, value)
	w.last = append(w.last[:0], k...)
	if w.block.Size() >= w.opt.BlockBytes {
		w.closeBlock()
	}
	return w.err
}

func (w *Writer) closeBlock() {
	h := w.write(w.block.Finish(), w.opt.Compress)
	w.open = &h
	w.props.Blocks++
	w.props.DataBytes = int64(w.offset) //nolint:gosec // the size of a file
}

// write puts out a block with its trailer.
func (w *Writer) write(data []byte, compress bool) Handle {
	kind := byte(plain)
	if compress {
		if packed := w.packed(data); packed != nil {
			data, kind = packed, flated
			w.props.Compressed++
		}
	}
	h := Handle{w.offset, uint32(len(data))} //nolint:gosec // at most maxBlock
	if len(data) > maxBlock {
		w.err = errors.Join(w.err, errors.New("entry too large for a table"))
	}
	w.out = append(append(w.out[:0], data...), kind)
	w.out = binary.LittleEndian.AppendUint32(w.out, record.Sum(w.out))
	w.put(w.out)
	return h
}

func (w *Writer) packed(data []byte) []byte {
	var out bytes.Buffer
	out.Write(binary.AppendUvarint(nil, uint64(len(data))))
	if w.pack == nil {
		w.pack, _ = flate.NewWriter(&out, flate.BestSpeed)
	} else {
		w.pack.Reset(&out)
	}
	if _, err := w.pack.Write(data); err != nil || w.pack.Close() != nil || out.Len() > len(data)-len(data)/8 {
		return nil
	}
	return out.Bytes()
}

func (w *Writer) put(b []byte) {
	if w.err != nil {
		return
	}
	n, err := w.w.Write(b)
	w.offset += uint64(n) //nolint:gosec // not negative
	w.err = err
}

// Size is the number of bytes so far.
func (w *Writer) Size() int64 { return int64(w.offset) + int64(w.block.Size()) } //nolint:gosec // the size of a file

// Finish writes what stands behind the blocks and returns the properties
// and the size of the file. A table has to have an entry.
func (w *Writer) Finish() (Props, int64, error) {
	if w.err == nil && w.props.Entries == 0 {
		w.err = errors.New("a table without entries")
	}
	if w.err != nil {
		return Props{}, 0, w.err
	}
	if w.block.Len() > 0 {
		w.closeBlock()
	}
	if w.open != nil {
		w.index.Add(w.last, w.open.append(nil))
	}
	w.props.Max = bytes.Clone(key.User(w.last))
	filter := w.write(bloom.Build(w.hashes, w.opt.FilterBits), false)
	w.props.FilterBits = w.opt.FilterBits
	w.props.IndexBytes = int64(w.index.Size())
	index := w.write(w.index.Finish(), false)
	b, err := json.Marshal(w.props)
	if err != nil {
		return Props{}, 0, err
	}
	props := w.write(b, false)
	w.put(footer(filter, index, props))
	if w.err == nil {
		w.err = w.w.Flush()
	}
	return w.props, int64(w.offset), w.err //nolint:gosec // the size of a file
}
