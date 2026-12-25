package client

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestRulesHaveSources finds a saved message for each part of each pattern.
func TestRulesHaveSources(t *testing.T) {
	var saved strings.Builder
	files, err := filepath.Glob("../sources/*-*.txt")
	if err != nil || len(files) == 0 {
		t.Fatal(files, err)
	}
	for _, file := range files {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		saved.Write(text)
	}
	for _, r := range rules {
		pattern := strings.ReplaceAll(r.pattern, "(?:for|on)", "on")
		for part := range strings.SplitSeq(pattern, "|") {
			if !regexp.MustCompile("(?m)" + part).MatchString(saved.String()) {
				t.Errorf("no saved run prints %q", part)
			}
		}
	}
}

func TestSplits(t *testing.T) {
	for value, want := range map[string]bool{"-xI": true, "-ab": true, "-9x": true, "-a1": true, "-a": false, "-": false, "--": false, "-12": false, "-1.5": false, "-a b": false, "-a-b": false, "--xI": false, "x-I": false, "": false} {
		if splits.MatchString(value) != want {
			t.Errorf("%q: want %v", value, want)
		}
	}
}

func TestRepeatedKey(t *testing.T) {
	for text, want := range map[string]string{
		`{"a":1,"a":2}`: "a", "{\"a\":1}\n{\"b\":{\"c\":1,\"c\":2}}\n": "c", `[{"a":1},{"a":1}]`: "", `{"a":{"a":1},"b":["a","a"]}`: "", `{"a":[],"a":1}`: "a", `{"a":`: "",
	} {
		if got := repeatedKey(strings.NewReader(text)); got != want {
			t.Errorf("%s: got %q", text, got)
		}
	}
}

// TestPublishStops keeps the file of another writer, and counts the file before it.
func TestPublishStops(t *testing.T) {
	private, folder := t.TempDir(), t.TempDir()
	for path, text := range map[string]string{private + "/a": "1", private + "/b": "2", folder + "/b": "other"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res := SplitResult{Files: []File{{Path: folder + "/a"}, {Path: folder + "/b"}}}
	if err := res.publish(private, []bool{false, false}); err == nil || res.Published != 1 {
		t.Errorf("%+v, %v", res, err)
	}
	if text, _ := os.ReadFile(folder + "/b"); string(text) != "other" {
		t.Errorf("the other writer lost its file: %q", text)
	}
}
