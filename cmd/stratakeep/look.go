package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/check"
	"github.com/betulaydurmuss/stratakeep/internal/inspect"
	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/report"
	"github.com/betulaydurmuss/stratakeep/internal/salvage"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

func init() {
	register(command{"stats", "show the levels of a store", statsCmd})
	register(command{"tables", "list the tables of a store", tablesCmd})
	register(command{"inspect", "look into a table, a log or a manifest", inspectCmd})
	register(command{"check", "read all of a store and find damage", checkCmd})
	register(command{"repair", "save what can be read into a new store", repairCmd})
	register(command{"compact", "merge everything into one run", compactCmd})
	register(command{"backup", "copy a store as it is now", backupCmd})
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

func inspectCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("inspect", stderr, "FILE")
	format := fs.format()
	n := fs.Int("entries", 0, "print so many entries of a table, or batches of a log")
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(1, 1), report.CheckFormat(*format)); err != nil {
		return err
	}
	path := fs.args[0]
	kind, err := inspect.KindOf(path)
	if err != nil {
		return err
	}
	dir, name := filepath.Split(path)
	switch kind {
	case inspect.KindTable:
		t, err := inspect.OpenTable(vfs.OS{}, path, *n)
		if err != nil {
			return err
		}
		return report.TableFile(stdout, *format, name, t)
	case inspect.KindLog:
		l, err := inspect.OpenLog(vfs.OS{}, path, *n, nil)
		if err != nil {
			return err
		}
		return report.LogFile(stdout, *format, name, l)
	default:
		list := []manifest.Edit{}
		if _, err := manifest.ReadFile(vfs.OS{}, dir, name, func(e manifest.Edit) { list = append(list, e) }); err != nil {
			return err
		}
		return report.ManifestFile(stdout, *format, name, list)
	}
}

func checkCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("check", stderr, "DIR")
	format := fs.format()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(1, 1), report.CheckFormat(*format)); err != nil {
		return err
	}
	r, err := check.Run(vfs.OS{}, fs.args[0])
	if err != nil {
		return err
	}
	if err := report.Check(stdout, *format, r); err != nil {
		return err
	}
	if !r.OK() {
		return errFailed
	}
	return nil
}

func repairCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("repair", stderr, "DIR NEW-DIR")
	format := fs.format()
	opt := fs.store()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(2, 2), report.CheckFormat(*format)); err != nil {
		return err
	}
	r, err := salvage.Run(vfs.OS{}, fs.args[0], fs.args[1], opt)
	if err != nil {
		return err
	}
	if err := report.Repair(stdout, *format, r); err != nil {
		return err
	}
	if len(r.Losses) > 0 {
		return errFailed
	}
	return nil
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

func backupCmd(args []string, _, stderr io.Writer) error {
	fs := newFlags("backup", stderr, "DIR NEW-DIR")
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(2, 2); err != nil {
		return err
	}
	db, err := stratakeep.Open(fs.args[0], &stratakeep.Options{MustExist: true})
	return with(db, err, func(db *stratakeep.DB) error { return db.Backup(fs.args[1]) })
}
