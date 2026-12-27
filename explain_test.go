package stratakeep

import (
	"fmt"
	"testing"
)

func TestExplain(t *testing.T) {
	db := memory(t, nil)
	for i := range 1000 {
		ok(t, db.Put([]byte(name(2*i)), []byte("old")))
	}
	ok(t, db.Delete([]byte(name(4))))
	ok(t, db.Compact())
	ok(t, db.Put([]byte(name(6)), []byte("new")))
	ok(t, db.Put([]byte(name(1998)), nil))
	ok(t, db.Flush())
	ok(t, db.Delete([]byte(name(8))))
	for k, want := range map[string]string{
		name(8):  "-1 deleted;",
		name(6):  "-1 missing;0 value;",
		name(10): "-1 missing;0 filter;1 value;",
		name(2):  "-1 missing;0 range;1 value;",
		name(4):  "-1 missing;0 range;1 filter;",
		"zebra":  "-1 missing;0 range;1 range;",
	} {
		p, err := db.Explain([]byte(k))
		ok(t, err)
		got := ""
		for _, s := range p.Steps {
			got += fmt.Sprintf("%d %s;", s.Level, s.Result)
			if s.Result == StepValue && (s.Seq == 0 || s.Blocks != 1) {
				t.Errorf("%s: %+v", k, s)
			}
		}
		if got != want {
			t.Errorf("%s: %s, want %s", k, got, want)
		}
		v, err := db.Get([]byte(k))
		if p.Found != (err == nil) || string(v) != string(p.Value) {
			t.Error(k, "differs from Get", p)
		}
	}
}
