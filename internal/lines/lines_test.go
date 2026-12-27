package lines

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	in := [][2]string{{"a", "<b>&\n"}, {"", ""}, {"\xff\x00", "text"}, {"höhe", "\x80"}}
	var b bytes.Buffer
	e := NewEncoder(&b)
	for _, x := range in {
		if err := Write(e, []byte(x[0]), []byte(x[1])); err != nil {
			t.Fatal(err)
		}
	}
	if want := `{"key":"a","value":"<b>&\n"}` + "\n"; !strings.HasPrefix(b.String(), want) || strings.Count(b.String(), "\n") != 4 {
		t.Error(b.String())
	}
	i := 0
	err := Read(&b, func(k, v []byte) error {
		if string(k) != in[i][0] || string(v) != in[i][1] {
			t.Errorf("%q %q", k, v)
		}
		i++
		return nil
	})
	if err != nil || i != len(in) {
		t.Error(i, err)
	}
}

func TestMistakes(t *testing.T) {
	broken := errors.New("broken")
	for in, want := range map[string]string{
		`{"key":"a"}`: "entry 1: want key", `{"key":"a","key64":"YQ==","value":""}`: "want key", `{"key":"a","value":""} x`: "entry 2",
		`{"key":"a","valeu":""}`: "valeu", `{"key":"stop","value":""}`: "broken",
	} {
		err := Read(strings.NewReader(in), func(k, _ []byte) error {
			if string(k) == "stop" {
				return broken
			}
			return nil
		})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Error(in, err)
		}
	}
}
