package main

import (
	"bytes"
	"strings"
	"testing"
)

func call(args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

type use struct {
	args string
	code int
	want string
}

// try runs commands. The arguments are cut at blanks; a ~ stands for one.
func try(t *testing.T, uses []use) {
	t.Helper()
	for _, c := range uses {
		args := strings.Fields(c.args)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "~", " ")
		}
		if code, out, stderr := call(args...); code != c.code || !strings.Contains(out+stderr, c.want) {
			t.Errorf("%s: exit %d, no %q in %.600s%s", c.args, code, c.want, out, stderr)
		}
	}
}

func TestUsage(t *testing.T) {
	try(t, []use{
		{"version", 0, "stratakeep dev"},
		{"", 2, "usage: stratakeep <command>"},
		{"help", 2, "commands:"},
		{"nope", 2, `unknown command "nope"`},
		{"scan -nope", 2, "not defined"},
	})
}
