package levels

import (
	"fmt"
	"strings"
	"testing"
)

// f makes a table from a short form: num, level, run, first and last key.
func f(num uint64, level int, run uint64, first, last string) *File {
	return &File{Num: num, Level: level, Run: run, Min: []byte(first), Max: []byte(last), Size: 100}
}

func build(t *testing.T, files ...*File) *Version {
	t.Helper()
	v, err := Build(files)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func nums(files []*File) string {
	var s []string
	for _, f := range files {
		s = append(s, fmt.Sprint(f.Num))
	}
	return strings.Join(s, " ")
}

func TestVersion(t *testing.T) {
	v := build(t, f(1, 0, 1, "a", "m"), f(5, 0, 5, "c", "x"), f(3, 1, 3, "k", "p"), f(2, 1, 3, "a", "c"))
	if s := nums(v.Files()); s != "5 1 2 3" {
		t.Error("newest first:", s)
	}
	r := v.Levels[1][0]
	for user, want := range map[string]uint64{"a": 2, "b": 2, "c": 2, "k": 3, "p": 3} {
		if got := r.Find([]byte(user)); got == nil || got.Num != want {
			t.Error(user, got)
		}
	}
	for _, user := range []string{"", "d", "q"} {
		if got := r.Find([]byte(user)); got != nil {
			t.Error(user, got.Num)
		}
	}
	for span, want := range map[string]string{"a z": "2 3", "d j": "", "c k": "2 3", "d l": "3", "q z": "", "A B": ""} {
		first, last, _ := strings.Cut(span, " ")
		if s := nums(r.Overlap([]byte(first), []byte(last))); s != want {
			t.Error(span, s)
		}
	}
	next, err := v.Apply(Edit{Out: []uint64{5, 1}, In: []*File{f(6, 1, 3, "d", "f")}})
	if err != nil || nums(next.Files()) != "2 6 3" || nums(v.Files()) != "5 1 2 3" || next.Size(1) != 300 || next.Deepest() != 1 {
		t.Error(err, nums(next.Files()))
	}
}

func TestBuildRefuses(t *testing.T) {
	for want, files := range map[string][]*File{
		"share keys": {f(1, 1, 1, "a", "c"), f(2, 1, 1, "c", "d")},
		"twice":      {f(1, 1, 1, "a", "c"), f(1, 2, 1, "c", "d")},
		"level 7":    {f(1, 7, 1, "a", "c")},
		"before it":  {f(1, 1, 1, "d", "c")},
	} {
		if _, err := Build(files); err == nil || !strings.Contains(err.Error(), want) {
			t.Error(want, err)
		}
	}
	if _, err := (&Version{}).Apply(Edit{Out: []uint64{4}}); err == nil {
		t.Error("took out nothing")
	}
}
