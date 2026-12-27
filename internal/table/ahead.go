package table

import (
	"errors"
	"io"

	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// aheadBytes are read at once by an iterator that will need all of a table.
const aheadBytes = 128 << 10

// ahead reads a file in large pieces.
type ahead struct {
	vfs.File
	at  int64
	buf []byte
}

// ReadAt implements io.ReaderAt, but not for many at once.
func (a *ahead) ReadAt(p []byte, off int64) (int, error) {
	if len(p) >= aheadBytes {
		return a.File.ReadAt(p, off)
	}
	if off < a.at || off+int64(len(p)) > a.at+int64(len(a.buf)) {
		if a.buf == nil {
			a.buf = make([]byte, aheadBytes)
		}
		n, err := a.File.ReadAt(a.buf[:aheadBytes], off)
		a.at, a.buf = off, a.buf[:n]
		if err != nil && !errors.Is(err, io.EOF) {
			a.buf = a.buf[:0]
			return 0, err
		}
	}
	n := copy(p, a.buf[off-a.at:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}
