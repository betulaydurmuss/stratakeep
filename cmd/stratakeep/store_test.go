package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// filled returns the directory of a store with some fruit in it.
func filled(t *testing.T) string {
	t.Helper()
	dir := filepath.ToSlash(filepath.Join(t.TempDir(), "s"))
	try(t, []use{
		{"put " + dir + " apple green", 0, ""},
		{"put " + dir + " pear yellow", 0, ""},
		{"put " + dir + " -hex ff00 raw", 0, ""},
	})
	return dir
}

func TestGetPutDel(t *testing.T) {
	d := filled(t)
	try(t, []use{
		{"get " + d + " apple", 0, "green\n"},
		{"get -hex " + d + " ff00", 0, "raw\n"},
		{"get -hex " + d + " xyz", 1, "invalid byte"},
		{"get " + d + " plum", 1, "not"},
		{"get " + d, 2, "usage:"},
		{"get " + d + "x apple", 1, "no store"},
		{"put " + d + " -- -k -v", 0, ""},
		{"get " + d + " -- -k", 0, "-v\n"},
		{"del " + d + " apple -hex", 1, "key"},
		{"del " + d + " apple pear", 0, ""},
		{"get " + d + " apple", 1, "not"},
		{"del " + d + "x apple", 1, "no store"},
	})
}

func TestScan(t *testing.T) {
	d := filled(t)
	for args, want := range map[string]string{
		"scan ~":                      "apple\tgreen\npear\tyellow\n\"\\xff\\x00\"\traw\n",
		"scan ~ -keys -limit 2":       "apple\npear\n",
		"scan ~ -keys p":              "pear\n",
		"scan ~ -keys -from b":        "pear\n\"\\xff\\x00\"\n",
		"scan ~ -keys -to b":          "apple\n",
		"scan ~ -reverse -keys -to z": "pear\napple\n",
	} {
		if code, out, e := call(strings.Fields(strings.Replace(args, "~", d, 1))...); code != 0 || out != want {
			t.Errorf("%s: %d %q %s", args, code, out, e)
		}
	}
	try(t, []use{{"scan " + d + " a -from b", 1, "either"}})
}

func TestLoadDump(t *testing.T) {
	d := filled(t)
	_, first, _ := call("dump", d)
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "x.jsonl"))
	if err := os.WriteFile(file, []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	try(t, []use{{"load -compress " + d + "2 " + file, 0, "loaded 3 entries"}, {"load " + d + " " + file + "x", 1, "x.jsonl"}})
	if _, again, _ := call("dump", d+"2"); again != first || strings.Count(first, "\n") != 3 {
		t.Errorf("%q became %q", first, again)
	}
}

func TestExplain(t *testing.T) {
	d := filled(t)
	try(t, []use{
		{"explain " + d + " apple", 0, "memory"},
		{"explain -format json " + d + " plum", 0, `"found": false`},
		{"explain -format xml " + d + " plum", 1, "xml"},
	})
}

func TestLook(t *testing.T) {
	d := filled(t)
	try(t, []use{
		{"compact " + d, 0, ""},
		{"stats " + d, 0, ""},
		{"stats -format json " + d, 0, `"levels"`},
		{"tables -format markdown " + d, 0, "| "},
		{"check " + d, 0, ""},
		{"backup " + d + " " + d + "-copy", 0, ""},
		{"backup " + d + " " + d + "-copy", 1, "empty"},
		{"get " + d + "-copy pear", 0, "yellow"},
		{"repair " + d + " " + d + "-new", 0, ""},
		{"get " + d + "-new pear", 0, "yellow"},
	})
	for pattern, want := range map[string]string{"*.sst": "apple", "*.log": "", "MANIFEST-*": ""} {
		files, _ := filepath.Glob(d + "/" + pattern)
		if len(files) == 0 {
			t.Fatal("no", pattern)
		}
		try(t, []use{{"inspect -entries 3 " + filepath.ToSlash(files[0]), 0, want}})
	}
	files, _ := filepath.Glob(d + "/*.sst")
	b, _ := os.ReadFile(files[0])
	b[3] ^= 1
	if err := os.WriteFile(files[0], b, 0o600); err != nil {
		t.Fatal(err)
	}
	try(t, []use{{"check " + d, 1, filepath.Base(files[0])}, {"repair " + d + " " + d + "-saved", 1, ""}})
}

func TestBenchCrash(t *testing.T) {
	d := filled(t)
	try(t, []use{
		{"bench -no-sync -ops 500 -keys 500 read random", 0, "random"},
		{"bench nothing", 1, "want one of"},
		{"bench -dir " + d, 1, "is not empty"},
		{"crash -writes 15 -format json", 0, `"points"`},
		{fmt.Sprint("crash -writes ", 1<<20), 1, ""},
		{"crash now", 2, "usage:"},
	})
}
