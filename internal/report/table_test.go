package report

import (
	"strings"
	"testing"
)

func TestTable(t *testing.T) {
	var b strings.Builder
	table(&b, Text, []string{"a", "b"}, [][]string{{"x\x1b[31m\n", "y"}, {"long cell", "z"}})
	if got := b.String(); got != "A          B\nx [31m     y\nlong cell  z\n" {
		t.Errorf("%q", got)
	}
	b.Reset()
	table(&b, Markdown, []string{"a"}, [][]string{{"x|<b>*"}})
	if got := b.String(); got != "| a |\n|---|\n| x\\|&lt;b&gt;\\* |\n" {
		t.Errorf("%q", got)
	}
}

func TestFormats(t *testing.T) {
	for f, ok := range map[string]bool{Text: true, JSON: true, Markdown: true, "xml": false, "": false} {
		if (CheckFormat(f) == nil) != ok {
			t.Errorf("%q", f)
		}
	}
}
