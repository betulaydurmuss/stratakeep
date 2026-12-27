package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/betulaydurmuss/stratakeep/internal/bench"
	"github.com/betulaydurmuss/stratakeep/internal/crash"
)

// Bench writes the results of workloads.
func Bench(w io.Writer, format string, list []bench.Result) error {
	if format == JSON {
		return writeJSON(w, list)
	}
	var b strings.Builder
	var rows [][]string
	for _, r := range list {
		amp, tables, blocks := "-", "-", "-"
		if r.WriteAmp > 0 {
			amp = fmt.Sprintf("%.1f", r.WriteAmp)
		}
		if r.Tables > 0 {
			tables, blocks = fmt.Sprintf("%.2f", r.Tables), fmt.Sprintf("%.2f", r.Blocks)
		}
		rows = append(rows, []string{r.Workload, num(r.Ops), fmt.Sprintf("%.0f", r.PerSec), ms(r.P50), ms(r.P99), ms(r.Max), amp, tables, blocks, ms(r.Stalled)})
	}
	table(&b, format, []string{"Load", "Ops", "Per second", "Median", "99%", "Longest", "Write amp", "Tables/read", "Blocks/read", "Stalled"}, rows)
	return finish(w, &b)
}

// Crash writes what crashes left. Points without a loss are only counted.
func Crash(w io.Writer, format string, r *crash.Report) error {
	if format == JSON {
		return writeJSON(w, r)
	}
	var b strings.Builder
	lost, most := r.Losses()
	heading(&b, format, 1, fmt.Sprintf("%s of writes, the power went out at %d changes to the disk, and again while opening", batches(r.Writes), len(r.Points)))
	type sum struct{ n, lost, most, broken int }
	sums, order := map[string]*sum{}, []string{}
	for _, p := range r.Points {
		if sums[p.Op] == nil {
			sums[p.Op] = &sum{}
			order = append(order, p.Op)
		}
		s := sums[p.Op]
		s.n++
		if p.Lost() > 0 {
			s.lost++
			s.most = max(s.most, p.Lost())
		}
		if p.Error != "" {
			s.broken++
		}
	}
	var rows [][]string
	for _, op := range order {
		s := sums[op]
		rows = append(rows, []string{op, num(s.n), num(s.broken), num(s.lost), num(s.most)})
	}
	table(&b, format, []string{"Before a", "Crashes", "Damaged", "Lost batches", "At most"}, rows)
	b.WriteString("\n")
	switch {
	case r.Broken() > 0:
		fmt.Fprintf(&b, "Damaged at %d points:\n", r.Broken())
		for i, p := range r.Points {
			if p.Error != "" {
				fmt.Fprintf(&b, "  %d, %s %s: %s\n", i+1, p.Op, plain(p.File), plain(p.Error))
			}
		}
	case lost == 0:
		b.WriteString("Every batch whose write had returned was there each time.\n")
	default:
		fmt.Fprintf(&b, "The last batches were gone at %d points, at most %d, but never one from the middle.\n", lost, most)
	}
	return finish(w, &b)
}
