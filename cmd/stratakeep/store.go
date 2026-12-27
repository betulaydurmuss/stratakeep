package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/lines"
	"github.com/betulaydurmuss/stratakeep/internal/report"
)

func init() {
	register(command{"get", "print the value of a key", getCmd})
	register(command{"put", "set a key", putCmd})
	register(command{"del", "delete keys", delCmd})
	register(command{"scan", "list keys in order", scanCmd})
	register(command{"load", "put lines of JSON into a store", loadCmd})
	register(command{"dump", "write a store as lines of JSON", dumpCmd})
	register(command{"explain", "show where a key is looked for", explainCmd})
}

// store are the flags about how a store is opened for writing.
func (f *flags) store() *stratakeep.Options {
	o := &stratakeep.Options{}
	f.StringVar(&o.Strategy, "strategy", stratakeep.Leveled, "how tables are merged: leveled or tiered")
	f.BoolVar(&o.Compress, "compress", false, "pack new tables with DEFLATE")
	return o
}

func (f *flags) format() *string {
	return f.String("format", report.Text, "output: table, json or markdown")
}

// want checks the number of arguments. Most is -1 for any number.
func (f *flags) want(least, most int) error {
	if n := len(f.args); n < least || most >= 0 && n > most {
		f.Usage()
		return errUsage
	}
	return nil
}

// reading opens a store without changing it.
func reading(dir string) (*stratakeep.DB, error) {
	return stratakeep.Open(dir, &stratakeep.Options{ReadOnly: true})
}

// with calls f with a store and closes it.
func with(db *stratakeep.DB, err error, f func(db *stratakeep.DB) error) error {
	if err != nil {
		return err
	}
	return errors.Join(f(db), db.Close())
}

func keyOf(s string, isHex bool) ([]byte, error) {
	if !isHex {
		return []byte(s), nil
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("key %q: %w", s, err)
	}
	return b, nil
}

func getCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("get", stderr, "DIR KEY")
	isHex := fs.Bool("hex", false, "the key is given in hex")
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(2, 2); err != nil {
		return err
	}
	k, err := keyOf(fs.args[1], *isHex)
	if err != nil {
		return err
	}
	db, err := reading(fs.args[0])
	return with(db, err, func(db *stratakeep.DB) error {
		v, err := db.Get(k)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s\n", v)
		return err
	})
}

func putCmd(args []string, _, stderr io.Writer) error {
	fs := newFlags("put", stderr, "DIR KEY VALUE")
	isHex := fs.Bool("hex", false, "the key is given in hex")
	opt := fs.store()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(3, 3); err != nil {
		return err
	}
	k, err := keyOf(fs.args[1], *isHex)
	if err != nil {
		return err
	}
	db, err := stratakeep.Open(fs.args[0], opt)
	return with(db, err, func(db *stratakeep.DB) error { return db.Put(k, []byte(fs.args[2])) })
}

func delCmd(args []string, _, stderr io.Writer) error {
	fs := newFlags("del", stderr, "DIR KEY...")
	isHex := fs.Bool("hex", false, "the keys are given in hex")
	opt := fs.store()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(2, -1); err != nil {
		return err
	}
	var b stratakeep.Batch
	for _, s := range fs.args[1:] {
		k, err := keyOf(s, *isHex)
		if err != nil {
			return err
		}
		b.Delete(k)
	}
	opt.MustExist = true
	db, err := stratakeep.Open(fs.args[0], opt)
	return with(db, err, func(db *stratakeep.DB) error { return db.Write(&b) })
}

func scanCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("scan", stderr, "DIR [PREFIX]")
	from := fs.String("from", "", "start with this key")
	to := fs.String("to", "", "stop before this key")
	limit := fs.Int("limit", 0, "stop after so many keys")
	reverse := fs.Bool("reverse", false, "start with the last key")
	keys := fs.Bool("keys", false, "print only the keys")
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(1, 2); err != nil {
		return err
	}
	var lower, upper []byte
	if len(fs.args) == 2 {
		if *from != "" || *to != "" {
			return errors.New("give either a prefix or -from and -to")
		}
		lower, upper = stratakeep.Prefix([]byte(fs.args[1]))
	} else {
		lower = []byte(*from)
		if *to != "" {
			upper = []byte(*to)
		}
	}
	db, err := reading(fs.args[0])
	return with(db, err, func(db *stratakeep.DB) error {
		it, err := db.Iter(lower, upper)
		if err != nil {
			return err
		}
		start, step := it.First, it.Next
		if *reverse {
			start, step = it.Last, it.Prev
		}
		n := 0
		for start(); it.Valid() && (*limit <= 0 || n < *limit); step() {
			n++
			line := report.Name(it.Key())
			if !*keys {
				line += "\t" + report.Name(it.Value())
			}
			if _, err := fmt.Fprintln(stdout, line); err != nil {
				_ = it.Close()
				return err
			}
		}
		return it.Close()
	})
}

func loadCmd(args []string, _, stderr io.Writer) error {
	fs := newFlags("load", stderr, "DIR [FILE]")
	opt := fs.store()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(1, 2); err != nil {
		return err
	}
	in, err := input(fs.args[1:])
	if err != nil {
		return err
	}
	defer in.Close()
	opt.NoSync = true
	db, err := stratakeep.Open(fs.args[0], opt)
	return with(db, err, func(db *stratakeep.DB) error {
		var b stratakeep.Batch
		n, size := 0, 0
		err := lines.Read(in, func(k, v []byte) error {
			b.Put(k, v)
			n++
			if size += len(k) + len(v); size < 1<<18 {
				return nil
			}
			size = 0
			defer b.Reset()
			return db.Write(&b)
		})
		if err != nil {
			return err
		}
		if err := errors.Join(db.Write(&b), db.Sync()); err != nil {
			return err
		}
		fmt.Fprintf(stderr, "loaded %d entries\n", n)
		return nil
	})
}

func dumpCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("dump", stderr, "DIR")
	if err := fs.read(args); err != nil {
		return err
	}
	if err := fs.want(1, 1); err != nil {
		return err
	}
	db, err := reading(fs.args[0])
	return with(db, err, func(db *stratakeep.DB) error {
		e := lines.NewEncoder(stdout)
		return db.Scan(nil, nil, func(k, v []byte) error { return lines.Write(e, k, v) })
	})
}

func explainCmd(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("explain", stderr, "DIR KEY")
	isHex := fs.Bool("hex", false, "the key is given in hex")
	format := fs.format()
	if err := fs.read(args); err != nil {
		return err
	}
	if err := errors.Join(fs.want(2, 2), report.CheckFormat(*format)); err != nil {
		return err
	}
	k, err := keyOf(fs.args[1], *isHex)
	if err != nil {
		return err
	}
	db, err := reading(fs.args[0])
	return with(db, err, func(db *stratakeep.DB) error {
		p, err := db.Explain(k)
		if err != nil {
			return err
		}
		return report.Path(stdout, *format, k, p)
	})
}
