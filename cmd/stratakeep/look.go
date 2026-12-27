package main

import (
	"bufio"
	"errors"
	"io"
	"os"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/report"
)

func init() {
	register(command{"stats", "show the levels of a store", statsCmd})
	register(command{"tables", "list the tables of a store", tablesCmd})
	register(command{"compact", "merge everything into one run", compactCmd})
}

// input opens a file, or takes the standard input.
func input(args []string) (io.ReadCloser, error) {
	if len(args) == 0 || args[0] == "-" {
		return io.NopCloser(bufio.NewReader(os.Stdin)), nil
	}
	return os.Open(args[0])
}

// show runs a command that prints a report about a store.
func show(name string, args []string, stdout, stderr io.Writer, f func(w io.Writer, format string, s stratakeep.Stats) error) error {
	fs := newFlags(name, stderr, "DIR")
	format := fs.format()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(1, 1), report.CheckFormat(*format)); err != nil {
		return err
	}
	db, err := reading(fs.args[0])
	return with(db, err, func(db *stratakeep.DB) error { return f(stdout, *format, db.Stats()) })
}

func statsCmd(args []string, stdout, stderr io.Writer) error {
	return show("stats", args, stdout, stderr, report.Stats)
}

func tablesCmd(args []string, stdout, stderr io.Writer) error {
	return show("tables", args, stdout, stderr, report.Tables)
}

func compactCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("compact", stderr, "DIR")
	format := fs.format()
	opt := fs.store()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(1, 1), report.CheckFormat(*format)); err != nil {
		return err
	}
	opt.MustExist = true
	db, err := stratakeep.Open(fs.args[0], opt)
	return with(db, err, func(db *stratakeep.DB) error {
		if err := db.Compact(); err != nil {
			return err
		}
		return report.Stats(stdout, *format, db.Stats())
	})
}
