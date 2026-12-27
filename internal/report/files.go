package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/betulaydurmuss/stratakeep/internal/check"
	"github.com/betulaydurmuss/stratakeep/internal/inspect"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/salvage"
)

// TableFile writes what is in a table.
func TableFile(w io.Writer, format, name string, t *inspect.Table) error {
	if format == JSON {
		return writeJSON(w, t)
	}
	var b strings.Builder
	p := t.Props
	heading(&b, format, 1, fmt.Sprintf("%s: %s, %d entries, %d of them deletions", name, Bytes(t.Size), p.Entries, p.Deletes))
	table(&b, format, []string{"Part", "Size"}, [][]string{
		{plural(p.Blocks, "block") + ", " + num(p.Compressed) + " packed", Bytes(p.DataBytes)},
		{"index", Bytes(p.IndexBytes)}, {fmt.Sprintf("filter, %d bits per key", p.FilterBits), Bytes(int64(t.FilterBytes))},
		{"keys before packing", Bytes(p.KeyBytes)}, {"values before packing", Bytes(p.ValueBytes)},
		{"writes", fmt.Sprintf("%d to %d", p.MinSeq, p.MaxSeq)},
	})
	heading(&b, format, 2, "Blocks")
	var rows [][]string
	for _, x := range t.Blocks {
		state := "ok"
		if x.Err != "" {
			state = x.Err
		}
		rows = append(rows, []string{num(int64(x.Offset)), Bytes(int64(x.Size)), num(x.Entries), short(Name(x.First), 40), state}) //nolint:gosec // the place in a file
	}
	table(&b, format, []string{"Offset", "Size", "Entries", "First key", "State"}, rows)
	entries(&b, format, t.Entries)
	return finish(w, &b)
}

func entries(b *strings.Builder, format string, list []inspect.Entry) {
	if len(list) == 0 {
		return
	}
	heading(b, format, 2, "Entries")
	var rows [][]string
	for _, e := range list {
		rows = append(rows, entry(e))
	}
	table(b, format, []string{"Write", "Kind", "Key", "Value"}, rows)
}

func entry(e inspect.Entry) []string {
	if e.Delete {
		return []string{num(e.Seq), "delete", short(Name(e.Key), 40), ""}
	}
	return []string{num(e.Seq), "set", short(Name(e.Key), 40), short(Name(e.Value), 40)}
}

// LogFile writes what is in a log.
func LogFile(w io.Writer, format, name string, l *inspect.Log) error {
	if format == JSON {
		return writeJSON(w, l)
	}
	var b strings.Builder
	heading(&b, format, 1, fmt.Sprintf("%s: %s, %s, %s", name, Bytes(l.Size), batches(l.Records), plural(l.Writes, "write")))
	if l.Damage != "" {
		b.WriteString(l.Damage + "\n")
	}
	var list []inspect.Entry
	for _, r := range l.Last {
		list = append(list, r.Entries...)
	}
	entries(&b, format, list)
	return finish(w, &b)
}

// ManifestFile writes the edits of a manifest.
func ManifestFile(w io.Writer, format, name string, list []manifest.Edit) error {
	if format == JSON {
		return writeJSON(w, list)
	}
	var b strings.Builder
	heading(&b, format, 1, name+": "+plural(len(list), "edit"))
	var rows [][]string
	for _, e := range list {
		var in, out []string
		for _, f := range e.In {
			in = append(in, fmt.Sprintf("%d in level %d", f.Num, f.Level))
		}
		for _, n := range e.Out {
			out = append(out, num(n))
		}
		log := "-"
		if e.Log > 0 {
			log = num(e.Log)
		}
		rows = append(rows, []string{num(e.Seq), log, strings.Join(out, ", "), strings.Join(in, ", ")})
	}
	table(&b, format, []string{"Write", "Log", "Tables out", "Tables in"}, rows)
	return finish(w, &b)
}

// Check writes what a check found.
func Check(w io.Writer, format string, r *check.Report) error {
	if format == JSON {
		return writeJSON(w, r)
	}
	var b strings.Builder
	state := "nothing is wrong"
	if !r.OK() {
		state = "damaged"
	}
	heading(&b, format, 1, fmt.Sprintf("%s: %s. Read %s with %s and %d entries, and %s with %s.", r.Dir, state,
		plural(r.Tables, "table"), plural(r.Blocks, "block"), r.Entries, plural(r.Logs, "log"), plural(r.Writes, "write")))
	if len(r.Findings) > 0 {
		b.WriteString("\n")
		var rows [][]string
		for _, f := range r.Findings {
			level := "note"
			if f.Bad {
				level = "bad"
			}
			rows = append(rows, []string{level, f.File, f.What})
		}
		table(&b, format, []string{"Level", "File", "What"}, rows)
	}
	return finish(w, &b)
}

// Repair writes what was saved.
func Repair(w io.Writer, format string, r *salvage.Report) error {
	if format == JSON {
		return writeJSON(w, r)
	}
	var b strings.Builder
	heading(&b, format, 1, fmt.Sprintf("Saved %s from %s and %s into %s.", plural(r.Keys, "key"), plural(r.Tables, "table"), plural(r.Logs, "log"), r.To))
	if r.Guessed {
		b.WriteString("There was no manifest to go by: keys that were deleted may be back.\n")
	}
	if len(r.Losses) > 0 {
		b.WriteString("\n")
		var rows [][]string
		for _, l := range r.Losses {
			rows = append(rows, []string{l.File, l.What})
		}
		table(&b, format, []string{"File", "Lost"}, rows)
	}
	return finish(w, &b)
}
