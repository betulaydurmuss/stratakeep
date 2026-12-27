package manifest

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

// The endings of the files with numbers.
const (
	TableExt = ".sst"
	LogExt   = ".log"
)

// Lock is the name of the file that marks a directory as in use.
const Lock = "LOCK"

// TableName names a table.
func TableName(num uint64) string { return fmt.Sprintf("%06d%s", num, TableExt) }

// LogName names a log.
func LogName(num uint64) string { return fmt.Sprintf("%06d%s", num, LogExt) }

// Parse returns the number of a table or log, and which of them it is.
func Parse(name string) (num uint64, ext string, ok bool) {
	ext = filepath.Ext(name)
	if ext != TableExt && ext != LogExt {
		return 0, "", false
	}
	num, err := strconv.ParseUint(strings.TrimSuffix(name, ext), 10, 64)
	return num, ext, err == nil
}
