package check

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

func store(t *testing.T) *vfs.Mem {
	t.Helper()
	sys := vfs.NewMem()
	db, err := stratakeep.OpenOn(sys, "d", &stratakeep.Options{MemtableBytes: 4000, TableBytes: 4000})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 300 {
		if err := db.Put(fmt.Appendf(nil, "k%03d", i), make([]byte, 40)); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Settle(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return sys
}

func first(t *testing.T, sys *vfs.Mem, ext string) string {
	t.Helper()
	names, _ := sys.List("d")
	for _, n := range names {
		if strings.HasSuffix(n, ext) {
			return n
		}
	}
	t.Fatal("no file", ext)
	return ""
}

func run(t *testing.T, sys *vfs.Mem) *Report {
	t.Helper()
	r, err := Run(sys, "d")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestGood(t *testing.T) {
	r := run(t, store(t))
	if !r.OK() || len(r.Findings) != 0 || r.Tables < 2 || r.Logs != 1 || int(r.Entries)+r.Writes != 300 || r.Blocks == 0 || r.Bytes == 0 {
		t.Errorf("%+v", r)
	}
	if _, err := Run(vfs.NewMem(), "d"); !errors.Is(err, manifest.ErrNone) {
		t.Error(err)
	}
}

func TestInUse(t *testing.T) {
	sys := vfs.NewMem()
	db, err := stratakeep.OpenOn(sys, "d", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := Run(sys, "d"); !errors.Is(err, vfs.ErrLocked) {
		t.Error(err)
	}
}

func TestFindings(t *testing.T) {
	write := func(sys *vfs.Mem, name, text string) error { return vfs.WriteFile(sys, "d/"+name, []byte(text)) }
	for want, spoil := range map[string]func(sys *vfs.Mem) error{
		"bad .sst checksum of a block": func(sys *vfs.Mem) error { return sys.Damage("d/"+first(t, sys, ".sst"), 30) },
		"bad .sst cannot be opened":    func(sys *vfs.Mem) error { return sys.Remove("d/" + first(t, sys, ".sst")) },
		"bad .sst corrupt table":       func(sys *vfs.Mem) error { return write(sys, first(t, sys, ".sst"), "x") },
		"bad .log good ones behind":    func(sys *vfs.Mem) error { return sys.Damage("d/"+first(t, sys, ".log"), 30) },
		"bad .log is missing":          func(sys *vfs.Mem) error { return sys.Rename("d/"+first(t, sys, ".log"), "d/999999.log") },
		"bad CURRENT corrupt manifest": func(sys *vfs.Mem) error { return write(sys, "CURRENT", "x") },
		"bad CURRENT no store":         func(sys *vfs.Mem) error { return sys.Remove("d/CURRENT") },
		"note 999999.sst is not used":  func(sys *vfs.Mem) error { return write(sys, "999999.sst", "x") },
		"note 000000.log is not used":  func(sys *vfs.Mem) error { return write(sys, "000000.log", "x") },
		"note MANIFEST-999999 old":     func(sys *vfs.Mem) error { return write(sys, "MANIFEST-999999", "x") },
		"note .log ends in the middle of": func(sys *vfs.Mem) error {
			name := first(t, sys, ".log")
			b, err := vfs.ReadFile(sys, "d/"+name)
			return errors.Join(err, write(sys, name, string(b[:len(b)-1])))
		},
		"bad .sst is not the table that": func(sys *vfs.Mem) error {
			names, _ := sys.List("d")
			var tables []string
			for _, n := range names {
				if strings.HasSuffix(n, ".sst") {
					tables = append(tables, n)
				}
			}
			b, err := vfs.ReadFile(sys, "d/"+tables[1])
			return errors.Join(err, write(sys, tables[0], string(b)))
		},
	} {
		sys := store(t)
		if err := spoil(sys); err != nil {
			t.Fatal(want, err)
		}
		r := run(t, sys)
		level, rest, _ := strings.Cut(want, " ")
		file, what, _ := strings.Cut(rest, " ")
		if len(r.Findings) != 1 || r.OK() != (level == "note") || !strings.HasSuffix(r.Findings[0].File, file) || !strings.Contains(r.Findings[0].What, what) {
			t.Errorf("%s: %+v", want, r.Findings)
		}
	}
}
