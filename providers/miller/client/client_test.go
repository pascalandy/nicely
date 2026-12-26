package client

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// TestRulesHaveSources finds a message of a saved run for each part of each pattern. Commands and help texts do not count.
func TestRulesHaveSources(t *testing.T) {
	var saved strings.Builder
	for _, name := range []string{"miller-experiments.txt", "miller-review-runs.txt", "miller-format-runs.txt"} {
		text, err := os.ReadFile("../sources/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(text)) {
			if !strings.HasPrefix(line, "$") && !strings.HasPrefix(line, "#") {
				saved.WriteString(line)
			}
		}
	}
	for _, r := range rules {
		pattern := strings.ReplaceAll(r.pattern, "is not valid (?:for|on)", "is not valid for|is not valid on")
		for part := range strings.SplitSeq(pattern, "|") {
			if !regexp.MustCompile("(?m)" + part).MatchString(saved.String()) {
				t.Errorf("no saved run prints %q", part)
			}
		}
	}
}

// TestCompare gives the records of the result, and the records that mlr reads in the written file.
func TestCompare(t *testing.T) {
	for _, tc := range []struct {
		name, to, want, got string
		code                contract.Code
	}{
		{"same", "dkvp", `{"a":"1"}`, `{"a":"1"}`, ""},
		{"line break of Windows", "csv", `{"a":"x\r\ny"}`, `{"a":"x\ny"}`, ""},
		{"other value", "dkvp", `{"a":"1"}`, `{"a":"2"}`, CodeUnsupportedValue},
		{"other name", "xtab", `{"a":"1"}`, `{"b":"1"}`, CodeUnsupportedValue},
		{"other order", "dkvp", `{"a":"1","b":"1"}`, `{"b":"1","a":"1"}`, CodeUnsupportedValue},
		{"lost record", "csvlite", `{"a":""}{"a":"1"}`, `{"a":"1"}`, CodeUnsupportedValue},
		{"lost last record", "csvlite", `{"a":"1"}{"a":""}`, `{"a":"1"}`, CodeUnsupportedValue},
		{"new record", "dkvp", `{"a":"1"}`, `{"a":"1"}{"b":"1"}`, CodeUnsupportedValue},
		{"no JSON", "dkvp", `{"a":"1"}`, `x`, CodeUnsupportedValue},
		{"numbers for names", "nidx", `{"a":"1"}`, `{"1":"1"}`, ""},
		{"short record", "csv", `{"a":"1","b":"2"}{"a":"3"}`, `{"a":"1","b":"2"}{"a":"3","b":""}`, ""},
		{"long record", "csv", `{"a":"1"}{"a":"3","b":"2"}`, `{"a":"1"}`, CodeMixedFields},
		{"other fields", "tsv", `{"a":"1"}{"b":"2"}`, `{"a":"1"}{"a":"2"}`, CodeMixedFields},
		{"other fields in blocks", "csvlite", `{"a":"1"}{"b":"2"}`, `{"a":"1"}{"b":"2"}`, ""},
		{"no field", "csv", `{}{}`, ``, CodeEmptyOutput},
		{"space for people", "pprint", `{"a b":"x y"}`, "", ""},
		{"line break for people", "box", `{"a":"x\ny"}`, "", CodeUnsupportedValue},
	} {
		var got rows
		if !forPeople(tc.to) {
			got = readRows(strings.NewReader(tc.got))
		}
		err := plan{to: tc.to}.compare(readRows(strings.NewReader(tc.want)), got)
		var own *Error
		if errors.As(err, &own); (err != nil || tc.code != "") && (own == nil || own.Code != tc.code) {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.code)
		}
	}
}

func TestCheckSeparators(t *testing.T) {
	for _, tc := range []struct {
		to, delimiter, ending string
		ok                    bool
	}{
		{"csv", "|", "crlf", true},
		{"nidx", "tab", "", true},
		{"dkvpx", ";", "", true},
		{"tsvlite", "", "lf", true},
		{"csv", "||", "", false},
		{"csv", "equals", "", false},
		{"dkvp", "=", "", false},
		{"csvlite", `\t`, "", false},
		{"csv", `"`, "", false},
		{"csv", "\u00a7", "", false},
		{"csvlite", "\x01", "", true},
		{"csv", "\x80", "", false},
		{"tsv", "pipe", "", false},
		{"asv", "pipe", "", false},
		{"json", "pipe", "", false},
		{"xtab", "pipe", "", false},
		{"asv", "", "crlf", false},
		{"json", "", "lf", false},
	} {
		p := plan{Request: Request{Flags: map[string]string{"output-delimiter": tc.delimiter, "line-ending": tc.ending}}, to: tc.to}
		if err := p.checkSeparators(); (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

// TestNumberedFiles gives the records of several files, where one file can lack a record or have one too many.
func TestNumberedFiles(t *testing.T) {
	dir := t.TempDir()
	copies := []string{filepath.Join(dir, "1"), filepath.Join(dir, "2")}
	for i, text := range []string{`{"a":"1"}`, `{"b":"2"}{"b":"3"}`} {
		if err := os.WriteFile(copies[i], []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for text, ok := range map[string]bool{
		`{"file":"1","record":{"a":"1"}}{"file":"2","record":{"b":"2"}}{"file":"2","record":{"b":"3"}}`: true,
		`{"file":"1","record":{"a":"1"}}{"file":"2","record":{"b":"2"}}`:                                false,
		`{"file":"1","record":{"a":"1"}}{"file":"1","record":{"b":"2"}}{"file":"2","record":{"b":"3"}}`: false,
		`{"file":"2","record":{"b":"2"}}{"file":"2","record":{"b":"3"}}`:                                false,
		`{"a":"1"}`: false, "": false,
	} {
		err := plan{to: "csv"}.compareAll(copies, &numbered{dec: json.NewDecoder(strings.NewReader(text))})
		if (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestCheckColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x")
	for text, ok := range map[string]bool{`{"a":"1"}{"a":"2"}`: true, `{"a":"1"}{"b":"2"}`: false, `{"a"`: false, `{}`: false} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := checkColumns(path, true); (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
		if err := checkColumns(path, false); (err == nil) != (ok || strings.Contains(text, `"b"`)) {
			t.Errorf("%s as blocks: %v", text, err)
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
