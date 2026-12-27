package stratakeep

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/betulaydurmuss/stratakeep/internal/manifest"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Backup puts a copy of the store as it is now into a directory that has no
// files. Reading and writing goes on. Tables never change, so where the file
// system can link files the copy takes no space at first.
func (db *DB) Backup(dir string) error {
	if !db.opt.ReadOnly {
		if err := db.Flush(); err != nil {
			return err
		}
	}
	v, err := db.view(nil)
	if err != nil {
		return err
	}
	defer v.release()
	if len(v.lists) > 0 && db.opt.ReadOnly {
		return errors.New("some writes are only in the log: open the store for writing first")
	}
	if err := db.fs.MkdirAll(dir); err != nil {
		return err
	}
	if names, err := db.fs.List(dir); err != nil || len(names) > 0 {
		return errors.Join(err, fmt.Errorf("%s is not empty", dir))
	}
	s := manifest.State{Version: v.version, Next: 1}
	for _, f := range v.version.Files() {
		name := manifest.TableName(f.Num)
		if err := vfs.Copy(db.fs, db.path(name), filepath.Join(dir, name)); err != nil {
			return err
		}
		s.Next, s.Seq = max(s.Next, f.Num+1, f.Run+1), max(s.Seq, f.MaxSeq)
	}
	man, err := manifest.Create(db.fs, dir, s.Next, manifest.State{Version: s.Version, Log: s.Next + 1, Next: s.Next + 2, Seq: s.Seq})
	if err != nil {
		return err
	}
	return man.Close()
}
