package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
)

// writes checks a report in all formats: text and Markdown have to have the
// words, and JSON has to be some.
func writes(t *testing.T, f func(w io.Writer, format string) error, words ...string) {
	t.Helper()
	for _, format := range []string{Text, Markdown, JSON} {
		var b bytes.Buffer
		if err := f(&b, format); err != nil {
			t.Fatal(err)
		}
		if format == JSON {
			if !json.Valid(b.Bytes()) {
				t.Error("no JSON:", b.String())
			}
			continue
		}
		for _, w := range words {
			if !strings.Contains(b.String(), w) {
				t.Errorf("%s has no %q:\n%s", format, w, b.String())
			}
		}
	}
}

func TestSmall(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KiB", 20 << 20: "20 MiB", 5 << 40: "5.0 TiB"} {
		if got := Bytes(n); got != want {
			t.Error(n, got)
		}
	}
	for in, want := range map[string]string{"a b": "a b", "höhe": "höhe", "": `""`, "\x00\xff": `"\x00\xff"`, "a\n": `"a\n"`} {
		if got := Name([]byte(in)); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
	for d, want := range map[time.Duration]string{1500: "1.5 µs", 2500000: "2.50 ms", 3 * time.Second: "3.00 s"} {
		if got := ms(d); got != want {
			t.Error(d, got)
		}
	}
	if short("abcdef", 4) != "abc…" || short("abc", 4) != "abc" || batches(1) != "1 batch" {
		t.Error("short")
	}
}

func file() *stratakeep.Table {
	return &stratakeep.Table{Num: 12, Level: 1, Run: 9, Size: 2048, Entries: 30, Deletes: 2, Min: []byte("aa"), Max: []byte("zz\x00")}
}

func stats() stratakeep.Stats {
	return stratakeep.Stats{Strategy: "leveled", Seq: 77, Memory: 100, MemoryLimit: 4096, Levels: []stratakeep.Level{
		{Level: 0}, {Level: 1, Bytes: 2048, Limit: 4096, Score: 0.5, Runs: []*levels.Run{{ID: 9, Files: []*levels.File{file()}}}},
	}}
}

func TestStats(t *testing.T) {
	writes(t, func(w io.Writer, f string) error { return Stats(w, f, stats()) }, "2.0 KiB in 1 table, leveled, 77 writes", "level 1", "1 in 1 run", "4.0 KiB", "0.50")
}

func TestTables(t *testing.T) {
	writes(t, func(w io.Writer, f string) error { return Tables(w, f, stats()) }, "1 table", "12", "aa", `x00"`)
}

func TestPath(t *testing.T) {
	p := stratakeep.Path{Found: true, Value: []byte("abc"), Steps: []stratakeep.Step{
		{Level: -1, Result: stratakeep.StepMissing}, {Level: 0, Run: 5, Table: 5, Result: stratakeep.StepFilter},
		{Level: 1, Run: 9, Table: 12, Result: stratakeep.StepValue, Blocks: 1, Cached: 1, Seq: 4},
	}}
	writes(t, func(w io.Writer, f string) error { return Path(w, f, []byte("k"), p) }, "k has a value of 3 B, 3 places", "the filter says no", "found, write 4", "1 from the cache", "level 1, run 9")
	writes(t, func(w io.Writer, f string) error { return Path(w, f, []byte("k"), stratakeep.Path{}) }, "k is not there")
}

type full struct{}

func (full) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestErrors(t *testing.T) {
	if Stats(full{}, Text, stats()) == nil || Stats(full{}, JSON, stats()) == nil {
		t.Error("the error is lost")
	}
}
