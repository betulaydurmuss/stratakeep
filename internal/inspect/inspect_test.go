package inspect

import (
	"fmt"
	"strings"
	"testing"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

func store(t *testing.T) (*vfs.Mem, string, string) {
	t.Helper()
	sys := vfs.NewMem()
	db, err := stratakeep.OpenOn(sys, "d", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 300 {
		if err := db.Put(fmt.Appendf(nil, "k%03d", i), []byte("value")); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Flush()
	for i := range 20 {
		_ = db.Delete(fmt.Appendf(nil, "k%03d", i))
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	names, _ := sys.List("d")
	var table, log string
	for _, n := range names {
		if strings.HasSuffix(n, ".sst") {
			table = "d/" + n
		}
		if strings.HasSuffix(n, ".log") {
			log = "d/" + n
		}
	}
	return sys, table, log
}

func TestTable(t *testing.T) {
	sys, path, _ := store(t)
	x, err := OpenTable(sys, path, 10)
	if err != nil {
		t.Fatal(err)
	}
	if x.Props.Entries != 300 || len(x.Entries) != 10 || string(x.Entries[9].Key) != "k009" || x.Entries[9].Seq != 10 || len(x.Blocks) != x.Props.Blocks || x.Size == 0 || x.FilterBytes == 0 {
		t.Errorf("%+v", x)
	}
	if _, err := OpenTable(sys, "d/none.sst", 1); err == nil {
		t.Error("opened nothing")
	}
}

func TestKindOf(t *testing.T) {
	for name, want := range map[string]Kind{"a/000001.sst": KindTable, "000001.log": KindLog, "MANIFEST-000004": KindManifest, "CURRENT": "", "x": ""} {
		if k, err := KindOf(name); k != want || (err == nil) != (want != "") {
			t.Error(name, k, err)
		}
	}
}
