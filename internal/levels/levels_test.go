package levels

import (
	"fmt"
	"math/rand/v2"
	"slices"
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

var lev = Config{Strategy: Leveled, Runs: 2, Base: 250, Growth: 10}

func TestLeveled(t *testing.T) {
	var cur [Count][]byte
	for _, c := range []struct {
		name, inputs string
		to           int
		run          uint64
		move         bool
		files        []*File
	}{
		{"nothing to do", "", 0, 0, false, []*File{f(1, 0, 1, "a", "b"), f(2, 1, 2, "a", "b")}},
		{"level 0 into an empty level", "2 1", 1, 0, false, []*File{f(1, 0, 1, "a", "b"), f(2, 0, 2, "a", "b")}},
		{"level 0 with what it touches", "5 4 1", 1, 9, false, []*File{f(4, 0, 4, "a", "b"), f(5, 0, 5, "a", "c"), f(1, 1, 9, "a", "b"), f(2, 1, 9, "d", "e")}},
		{"one table moves", "1", 2, 0, true, []*File{f(1, 1, 9, "a", "b"), f(2, 1, 9, "d", "e"), f(3, 1, 9, "f", "g")}},
		{"the next in turn", "2 7", 2, 8, false, []*File{f(1, 1, 9, "a", "b"), f(2, 1, 9, "d", "e"), f(3, 1, 9, "f", "g"), f(7, 2, 8, "e", "f")}},
		{"runs of the other strategy", "3 2 1", 2, 0, false, []*File{f(1, 2, 1, "a", "b"), f(2, 2, 2, "a", "e"), f(3, 2, 3, "a", "g")}},
	} {
		j := lev.Pick(build(t, c.files...), &cur)
		if c.inputs == "" {
			if j != nil {
				t.Error(c.name, j)
			}
			continue
		}
		if j == nil || nums(j.Inputs) != c.inputs || j.To != c.to || j.Run != c.run || j.Move != c.move || j.Reason == "" {
			t.Errorf("%s: %+v", c.name, j)
		}
	}
	if lev.Limit(1) != 250 || lev.Limit(3) != 25000 {
		t.Error("limits")
	}
}

func TestTiered(t *testing.T) {
	c := Config{Strategy: Tiered, Runs: 3}
	var cur [Count][]byte
	if j := c.Pick(build(t, f(1, 0, 1, "a", "b"), f(2, 0, 2, "a", "b"), f(3, 1, 3, "a", "b")), &cur); j != nil {
		t.Error(j)
	}
	j := c.Pick(build(t, f(1, 1, 1, "a", "b"), f(2, 1, 2, "a", "b"), f(3, 1, 3, "a", "b"), f(9, 2, 9, "a", "z")), &cur)
	if j == nil || nums(j.Inputs) != "3 2 1" || j.To != 2 || j.Run != 0 || j.Move {
		t.Errorf("%+v", j)
	}
	j = c.Pick(build(t, f(1, 6, 1, "a", "b"), f(2, 6, 2, "a", "b"), f(3, 6, 3, "a", "b")), &cur)
	if j == nil || j.To != 6 {
		t.Errorf("last level: %+v", j)
	}
}

func TestOlder(t *testing.T) {
	v := build(t, f(1, 1, 1, "a", "f"), f(2, 2, 2, "a", "c"), f(3, 2, 2, "x", "z"), f(4, 4, 4, "e", "h"))
	j := &Job{Inputs: []*File{v.Levels[1][0].Files[0], v.Levels[2][0].Files[0]}, To: 2}
	for user, want := range map[string]bool{"a": false, "d": false, "e": true, "f": true, "y": true} {
		if j.Older(v, []byte(user)) != want {
			t.Error(user)
		}
	}
}

func TestWhole(t *testing.T) {
	if lev.Whole(&Version{}) != nil {
		t.Error("merges nothing")
	}
	v := build(t, f(1, 0, 1, "a", "f"), f(2, 1, 2, "a", "c"), f(3, 1, 2, "x", "z"))
	if j := lev.Whole(v); len(j.Inputs) != 3 || j.To != 2 {
		t.Errorf("does not fit level 1: %+v", j)
	}
}

// TestSettles lets both strategies work on a store that is only numbers:
// every merge must end up in a valid version, and at some time they must stop.
func TestSettles(t *testing.T) {
	for _, c := range []Config{lev, {Strategy: Tiered, Runs: 3}} {
		t.Run(c.Strategy, func(t *testing.T) {
			v, cur, num := &Version{}, [Count][]byte{}, uint64(0)
			for range 400 {
				num++
				a, b := rand.IntN(900), rand.IntN(100)
				var err error
				if v, err = v.Apply(Edit{In: []*File{f(num, 0, num, fmt.Sprintf("%03d", a), fmt.Sprintf("%03d", a+b))}}); err != nil {
					t.Fatal(err)
				}
				for steps := 0; ; steps++ {
					j := c.Pick(v, &cur)
					if j == nil {
						break
					}
					if steps > 200 {
						t.Fatal("does not stop")
					}
					first, last := span(j.Inputs)
					num++
					run := j.Run
					if run == 0 {
						run = num
					}
					var out []uint64
					for _, x := range j.Inputs {
						out = append(out, x.Num)
					}
					if v, err = v.Apply(Edit{Out: out, In: []*File{f(num, j.To, run, string(first), string(last))}}); err != nil {
						t.Fatal(err, j.Reason)
					}
				}
			}
			if i := slices.IndexFunc(v.Levels[:], func(r []*Run) bool { return len(r) >= 3 }); i >= 0 {
				t.Error("level", i, "still has", len(v.Levels[i]), "runs")
			}
		})
	}
}
