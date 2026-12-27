package manifest

import (
	"errors"
	"testing"

	"github.com/betulaydurmuss/stratakeep/internal/levels"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

func file(num uint64, level int) *levels.File {
	return &levels.File{Num: num, Level: level, Run: num, Min: []byte{0, 0xff}, Max: []byte("z"), Size: 10}
}

func edits() []Edit {
	return []Edit{
		{Edit: levels.Edit{In: []*levels.File{file(4, 0)}}, Log: 5, Next: 6, Seq: 100},
		{Edit: levels.Edit{Out: []uint64{4}, In: []*levels.File{file(4, 1)}}},
		{Edit: levels.Edit{In: []*levels.File{file(7, 0)}}, Log: 8, Next: 9, Seq: 200},
	}
}

func store(t *testing.T, sys vfs.FS) *Log {
	t.Helper()
	l, err := Create(sys, "d", 2, State{Version: &levels.Version{}, Log: 1, Next: 3})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range edits() {
		if err := l.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

func TestReadBack(t *testing.T) {
	sys := vfs.NewMem()
	if _, _, err := Read(sys, "d", nil); !errors.Is(err, ErrNone) {
		t.Error(err)
	}
	l := store(t, sys)
	n := 0
	s, num, err := Read(sys, "d", func(Edit) { n++ })
	if err != nil || num != 2 || n != 4 || s.Log != 8 || s.Next != 9 || s.Seq != 200 {
		t.Fatal(err, num, n, s)
	}
	files := s.Version.Files()
	if len(files) != 2 || files[0].Num != 7 || files[1].Level != 1 || string(files[1].Min) != "\x00\xff" {
		t.Error(files)
	}
	size, err := vfs.ReadFile(sys, "d/"+Name(2))
	if err != nil || l.Size() != int64(len(size)) || l.Close() != nil {
		t.Error(l.Size(), err)
	}
	// A new one starts where the old one stood.
	if _, err := Create(sys, "d", 9, s); err != nil {
		t.Fatal(err)
	}
	if again, num, err := Read(sys, "d", nil); err != nil || num != 9 || len(again.Version.Files()) != 2 || again.Seq != 200 {
		t.Error(num, err)
	}
}

func TestCutOff(t *testing.T) {
	sys := vfs.NewMem()
	store(t, sys)
	data, _ := vfs.ReadFile(sys, "d/"+Name(2))
	seen := map[uint64]bool{}
	for cut := range len(data) + 1 {
		if err := vfs.WriteFile(sys, "d/"+Name(2), data[:cut]); err != nil {
			t.Fatal(err)
		}
		s, _, err := Read(sys, "d", nil)
		if err != nil {
			if !errors.Is(err, ErrCorrupt) || cut > 100 {
				t.Fatal(cut, err)
			}
			continue
		}
		seen[s.Seq] = true
	}
	if len(seen) != 3 {
		t.Error(seen)
	}
}

func TestDamaged(t *testing.T) {
	for name, at := range map[string]int{Name(2): 12, Current: 3} {
		sys := vfs.NewMem()
		store(t, sys)
		if err := sys.Damage("d/"+name, at); err != nil {
			t.Fatal(err)
		}
		if _, _, err := Read(sys, "d", nil); !errors.Is(err, ErrCorrupt) {
			t.Error(name, err)
		}
	}
	sys := vfs.NewMem()
	store(t, sys)
	if err := sys.Remove("d/" + Name(2)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Read(sys, "d", nil); !errors.Is(err, ErrCorrupt) {
		t.Error("without its manifest", err)
	}
}

// TestCreateAndCrash stops at every step of replacing a manifest.
func TestCreateAndCrash(t *testing.T) {
	for stop := range 8 {
		sys := vfs.NewMem()
		store(t, sys)
		old, _, err := Read(sys, "d", nil)
		if err != nil {
			t.Fatal(err)
		}
		n, broken := 0, errors.New("power")
		sys.Hook = func(string, string) error {
			if n++; n > stop {
				return broken
			}
			return nil
		}
		_, err = Create(sys, "d", 9, old)
		after := sys.Crash(nil)
		s, num, readErr := Read(after, "d", nil)
		if readErr != nil || s.Seq != 200 || err == nil && num != 9 {
			t.Error(stop, num, readErr, err)
		}
	}
}

func TestNames(t *testing.T) {
	if n, ok := Number(Name(1234567)); !ok || n != 1234567 {
		t.Error(n, ok)
	}
	for _, s := range []string{"", "MANIFEST-", "MANIFEST-x", "000001.log"} {
		if _, ok := Number(s); ok {
			t.Error(s)
		}
	}
}

func TestParse(t *testing.T) {
	if n, ext, ok := Parse(TableName(12)); n != 12 || ext != TableExt || !ok {
		t.Error(n, ext, ok)
	}
	if n, ext, ok := Parse(LogName(9999999)); n != 9999999 || ext != LogExt || !ok {
		t.Error(n, ext, ok)
	}
	for _, s := range []string{"LOCK", "x.sst", "12.txt", "-1.log", ""} {
		if _, _, ok := Parse(s); ok {
			t.Error(s)
		}
	}
}
