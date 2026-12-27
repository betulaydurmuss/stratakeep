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
	"github.com/betulaydurmuss/stratakeep/internal/bench"
	"github.com/betulaydurmuss/stratakeep/internal/check"
	"github.com/betulaydurmuss/stratakeep/internal/crash"
	"github.com/betulaydurmuss/stratakeep/internal/inspect"
	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/measure"
	"github.com/betulaydurmuss/stratakeep/internal/salvage"
	sst "github.com/betulaydurmuss/stratakeep/internal/table"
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

func TestTableFile(t *testing.T) {
	x := &inspect.Table{Size: 3000, FilterBytes: 40, Props: sst.Props{Entries: 2, Deletes: 1, Blocks: 2, FilterBits: 10}, Blocks: []sst.BlockInfo{{Entries: 2, First: []byte("a")}, {Err: "checksum"}},
		Entries: []inspect.Entry{{Seq: 3, Key: []byte("a"), Value: []byte("v")}, {Seq: 4, Delete: true, Key: []byte("b")}}}
	writes(t, func(w io.Writer, f string) error { return TableFile(w, f, "x.sst", x) }, "x.sst: 2.9 KiB, 2 entries, 1 of them deletions", "10 bits per key", "checksum", "delete", "set")
}

func TestLogFile(t *testing.T) {
	l := &inspect.Log{Size: 10, Records: 1, Writes: 1, Last: []inspect.Record{{Entries: []inspect.Entry{{Seq: 8, Key: []byte("a")}}}}, Damage: "the records end"}
	writes(t, func(w io.Writer, f string) error { return LogFile(w, f, "x.log", l) }, "x.log: 10 B, 1 batch, 1 write", "the records end", "8")
}

func TestManifestFile(t *testing.T) {
	list := []manifest.Edit{{Edit: levels.Edit{In: []*levels.File{file()}, Out: []uint64{3, 4}}, Log: 5, Seq: 70}, {}}
	writes(t, func(w io.Writer, f string) error { return ManifestFile(w, f, "M", list) }, "M: 2 edits", "12 in level 1", "3, 4", "70")
}

func TestCheck(t *testing.T) {
	r := &check.Report{Dir: "d", Tables: 2, Findings: []check.Finding{{Bad: true, File: "x.sst", What: "bad block"}, {File: "y.log", What: "loose end"}}}
	writes(t, func(w io.Writer, f string) error { return Check(w, f, r) }, "d: damaged", "2 tables", "bad block", "note")
	writes(t, func(w io.Writer, f string) error { return Check(w, f, &check.Report{Dir: "d"}) }, "nothing is wrong")
}

func TestRepair(t *testing.T) {
	r := &salvage.Report{To: "new", Guessed: true, Keys: 5, Losses: []salvage.Loss{{File: "x.sst", What: "gone"}}}
	writes(t, func(w io.Writer, f string) error { return Repair(w, f, r) }, "Saved 5 keys", "into new", "may be back", "gone")
}

func TestBench(t *testing.T) {
	r := []bench.Result{{Config: bench.Config{Workload: "read", Ops: 10}, PerSec: 1234.4, Summary: measure.Summary{P50: 1500}, Tables: 1.5, Blocks: .75}, {Config: bench.Config{Workload: "fill"}, WriteAmp: 4.25}}
	writes(t, func(w io.Writer, f string) error { return Bench(w, f, r) }, "read", "1234", "1.5 µs", "1.50", "0.75", "4.2")
}

func TestCrash(t *testing.T) {
	r := &crash.Report{Config: crash.Config{Writes: 9}, Points: []crash.Point{{Op: "write", Acked: 3, Kept: 3}, {Op: "write", Acked: 5, Kept: 5}, {Op: "sync", Acked: 5, Kept: 6}}}
	writes(t, func(w io.Writer, f string) error { return Crash(w, f, r) }, "9 batches", "at 3 changes", "Every batch whose write had returned was there")
	r.Points[1].Kept = 1
	writes(t, func(w io.Writer, f string) error { return Crash(w, f, r) }, "gone at 1 points, at most 4")
	r.Points[2].Error = "odd content"
	writes(t, func(w io.Writer, f string) error { return Crash(w, f, r) }, "Damaged at 1 points", "odd content")
}

type full struct{}

func (full) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestErrors(t *testing.T) {
	if Stats(full{}, Text, stats()) == nil || Stats(full{}, JSON, stats()) == nil {
		t.Error("the error is lost")
	}
}
