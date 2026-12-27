package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/betulaydurmuss/stratakeep"
)

// Stats writes how a store is built and what it did.
func Stats(w io.Writer, format string, s stratakeep.Stats) error {
	if format == JSON {
		return writeJSON(w, s)
	}
	var b strings.Builder
	heading(&b, format, 1, fmt.Sprintf("%s in %s, %s, %s", Bytes(s.Bytes()), plural(s.Tables(), "table"), s.Strategy, plural(int(s.Seq), "write"))) //nolint:gosec // a count
	var rows [][]string
	rows = append(rows, []string{"memory", "-", num(s.MemoryEntries), Bytes(s.Memory), Bytes(s.MemoryLimit), "-"})
	for _, l := range s.Levels {
		if len(l.Runs) == 0 {
			continue
		}
		var entries uint64
		tables := 0
		for _, r := range l.Runs {
			tables += len(r.Files)
			for _, f := range r.Files {
				entries += f.Entries
			}
		}
		limit := "-"
		if l.Limit > 0 {
			limit = Bytes(l.Limit)
		}
		rows = append(rows, []string{"level " + num(l.Level), fmt.Sprintf("%d in %s", tables, plural(len(l.Runs), "run")), num(entries), Bytes(l.Bytes), limit, fmt.Sprintf("%.2f", l.Score)})
	}
	table(&b, format, []string{"Place", "Tables", "Entries", "Size", "Limit", "Score"}, rows)
	return finish(w, &b)
}

// Tables lists the tables of a store.
func Tables(w io.Writer, format string, s stratakeep.Stats) error {
	list := []*stratakeep.Table{}
	var rows [][]string
	for _, l := range s.Levels {
		for _, r := range l.Runs {
			for _, f := range r.Files {
				list = append(list, f)
				rows = append(rows, []string{num(f.Num), num(f.Level), num(f.Run), Bytes(f.Size), num(f.Entries), num(f.Deletes), short(Name(f.Min), 40), short(Name(f.Max), 40)})
			}
		}
	}
	if format == JSON {
		return writeJSON(w, list)
	}
	var b strings.Builder
	heading(&b, format, 1, plural(len(list), "table"))
	table(&b, format, []string{"Table", "Level", "Run", "Size", "Entries", "Deletions", "First key", "Last key"}, rows)
	return finish(w, &b)
}

var results = map[string]string{
	stratakeep.StepValue: "found", stratakeep.StepDeleted: "found a deletion", stratakeep.StepRange: "no table there reaches over the key",
	stratakeep.StepFilter: "the filter says no", stratakeep.StepMissing: "not there",
}

// Path writes the way of a lookup.
func Path(w io.Writer, format string, key []byte, p stratakeep.Path) error {
	if format == JSON {
		return writeJSON(w, p)
	}
	var b strings.Builder
	answer := "is not there"
	if p.Found {
		answer = "has a value of " + Bytes(int64(len(p.Value)))
	}
	heading(&b, format, 1, fmt.Sprintf("%s %s, %s, %s", short(Name(key), 60), answer, plural(len(p.Steps), "place"), ms(p.Took)))
	var rows [][]string
	for _, s := range p.Steps {
		place, t, blocks := "memory", "-", "-"
		if s.Level >= 0 {
			place, blocks = fmt.Sprintf("level %d, run %d", s.Level, s.Run), num(s.Blocks)
			if s.Cached > 0 {
				blocks += " from the cache"
			}
		}
		if s.Table > 0 {
			t = num(s.Table)
		}
		what := results[s.Result]
		if s.Seq > 0 {
			what += fmt.Sprintf(", write %d", s.Seq)
		}
		rows = append(rows, []string{place, t, what, blocks})
	}
	table(&b, format, []string{"Place", "Table", "Result", "Blocks"}, rows)
	return finish(w, &b)
}
