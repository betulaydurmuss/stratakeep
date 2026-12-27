package main

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/report"
)

func init() {
	register(command{"get", "print the value of a key", getCmd})
	register(command{"put", "set a key", putCmd})
	register(command{"del", "delete keys", delCmd})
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
