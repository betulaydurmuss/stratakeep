// Package record writes payloads one behind the other so that a reader finds
// out where a crash or a bad disk cut them off. In front of each stand a
// checksum and its length.
package record

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
)

const (
	headSize = 8
	// Max is the size of the largest payload.
	Max = 1 << 30
)

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// Sum is the checksum that all files of the store use.
func Sum(parts ...[]byte) uint32 {
	var c uint32
	for _, p := range parts {
		c = crc32.Update(c, castagnoli, p)
	}
	return c
}

// Append adds payload as a record to dst. An empty one is not possible: a
// run of zeros must never look like a record.
func Append(dst, payload []byte) []byte {
	if len(payload) == 0 || len(payload) > Max {
		panic(fmt.Sprintf("record of %d bytes", len(payload)))
	}
	size := binary.LittleEndian.AppendUint32(nil, uint32(len(payload))) //nolint:gosec // at most Max
	dst = binary.LittleEndian.AppendUint32(dst, Sum(size, payload))
	dst = append(dst, size...)
	return append(dst, payload...)
}

// Damage is returned where the records stop making sense.
type Damage struct {
	// Offset is where the bad record starts, and Left the number of bytes
	// from there to the end.
	Offset, Left int64
	// More is set if a good record follows. Then it was not the end of the
	// file that got lost.
	More bool
}

func (d *Damage) Error() string {
	if d.More {
		return fmt.Sprintf("damaged record at byte %d, with good ones behind it", d.Offset)
	}
	return fmt.Sprintf("the records end at byte %d, %d bytes behind it are no record", d.Offset, d.Left)
}

// Reader goes through records.
type Reader struct {
	data []byte
	at   int
}

// NewReader reads the records in data.
func NewReader(data []byte) *Reader { return &Reader{data: data} }

// Offset is where the next record starts.
func (r *Reader) Offset() int64 { return int64(r.at) }

func parse(b []byte) (payload []byte, size int, ok bool) {
	if len(b) < headSize {
		return nil, 0, false
	}
	n := binary.LittleEndian.Uint32(b[4:])
	if n == 0 || n > Max || int(n) > len(b)-headSize {
		return nil, 0, false
	}
	size = headSize + int(n)
	payload = b[headSize:size:size]
	return payload, size, Sum(b[4:headSize], payload) == binary.LittleEndian.Uint32(b)
}

// Next returns the next payload, io.EOF behind the last, or a Damage. The
// payload shares memory with the data of the reader.
func (r *Reader) Next() ([]byte, error) {
	rest := r.data[r.at:]
	if len(rest) == 0 {
		return nil, io.EOF
	}
	payload, size, ok := parse(rest)
	if !ok {
		d := &Damage{Offset: int64(r.at), Left: int64(len(rest))}
		if size > 0 {
			_, _, d.More = parse(rest[size:])
		}
		return nil, d
	}
	r.at += size
	return payload, nil
}
