package report

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

// writes checks a report in all formats: text and Markdown have to have the
// words, and JSON has to be some.
func writes(t *testing.T, f func(w io.Writer, format string) error, words ...string) {
	t.Helper()
	for _, format := range []string{Text, Markdown, JSON} {
		var b bytes.Buffer
		if err := f(&b, format); err != nil {
			t.Fatal(err)
		}
		if format == JSON {
			if !json.Valid(b.Bytes()) {
				t.Error("no JSON:", b.String())
			}
			continue
		}
		for _, w := range words {
			if !strings.Contains(b.String(), w) {
				t.Errorf("%s has no %q:\n%s", format, w, b.String())
			}
		}
	}
}

func TestSmall(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KiB", 20 << 20: "20 MiB", 5 << 40: "5.0 TiB"} {
		if got := Bytes(n); got != want {
			t.Error(n, got)
		}
	}
	for in, want := range map[string]string{"a b": "a b", "höhe": "höhe", "": `""`, "\x00\xff": `"\x00\xff"`, "a\n": `"a\n"`} {
		if got := Name([]byte(in)); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
	for d, want := range map[time.Duration]string{1500: "1.5 µs", 2500000: "2.50 ms", 3 * time.Second: "3.00 s"} {
		if got := ms(d); got != want {
			t.Error(d, got)
		}
	}
	if short("abcdef", 4) != "abc…" || short("abc", 4) != "abc" || batches(1) != "1 batch" {
		t.Error("short")
	}
}
