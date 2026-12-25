package client

import (
	"slices"
	"testing"
)

func TestParseRow(t *testing.T) {
	const start = "rw-r--r-- 1000/1000         3 2026-01-02 03:04:05.25 "
	for line, want := range map[string]Entry{
		"-" + start + `"n\nl \"\303\251\\"`:      {Name: "n\nl \"é\\", Kind: KindFile},
		"l" + start + `"s -> x" -> "a \"b"`:      {Name: "s -> x", Target: `a "b`, Kind: KindSymlink},
		"h" + start + `"h" link to "a"`:          {Name: "h", Target: "a", Kind: KindHardLink},
		"V" + start + `"label"--Volume Header--`: {Name: "label", Kind: KindLabel},
		"b" + start + `"disk"`:                   {Name: "disk", Kind: KindOther},
		"-" + start + `  "padded"`:               {Name: "padded", Kind: KindFile},
	} {
		got, ok := parseRow("block 7: " + line)
		if !ok || got.Name != want.Name || got.Target != want.Target || got.Kind != want.Kind || got.Size != 3 || got.Modified.Nanosecond() != 250_000_000 {
			t.Errorf("%s: %+v %v", line, got, ok)
		}
	}
	for _, line := range []string{"", "-" + start + `"a`, "-" + start + `"a" more`, "l" + start + `"a"`, "l" + start + `"a" -> b`} {
		if got, ok := parseRow("block 7: " + line); ok {
			t.Errorf("accepted %q as %+v", line, got)
		}
	}
}

func TestLongYear(t *testing.T) {
	if early, ok := parseRow(`block 0: -rw-r--r-- 0/0 3 500-01-02 00:00:00 "a"`); !ok || early.Modified.Year() != 500 {
		t.Errorf("%+v %v", early, ok)
	}
	got, ok := parseRow(`block 0: -rw-r--r-- 0/0 3 33658-09-27 01:46:39 "a"`)
	if !ok || got.Modified.Format("2006-01-02T15:04:05Z07:00") != "33658-09-27T01:46:39Z" {
		t.Errorf("%+v %v", got, ok)
	}
}

func TestParseComparison(t *testing.T) {
	got, ok := parseComparison("\"a\": Mod time differs\n\"h\": Not linked to \"a\"\n",
		messages([]byte("/usr/my bin/tar: \"s\": Warning: Cannot readlink: No such file or directory\ntar: \"d/b\": Cannot stat: Not a directory\ntar: Exiting with failure status due to previous errors\n")))
	want := []Difference{{"a", "modified"}, {"h", "link"}, {"s", "missing"}, {"d/b", "missing"}}
	if !ok || got.SameContent || !slices.Equal(got.Differences, want) {
		t.Errorf("%+v %v", got, ok)
	}
	if got, ok := parseComparison("\"a\": Uid differs\n", nil); !ok || !got.SameContent {
		t.Errorf("%+v %v", got, ok)
	}
	for _, bad := range [][2]string{{"\"a\": Colour differs\n", ""}, {"a: Size differs\n", ""}, {"", "tar: \"a\": Cannot open: Permission denied\n"}} {
		if _, ok := parseComparison(bad[0], messages([]byte(bad[1]))); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestStoredName(t *testing.T) {
	for path, want := range map[string]string{
		"a": "a", "./a": "./a", "/a/b": "a/b", "../../a": "a", "d/../e/f": "e/f", "..": ".", "/": ".", ".": ".",
	} {
		if got := storedName(path); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
}
