package client

import (
	"os"
	"regexp"
	"strings"
	"testing"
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

// TestMisfit names the texts that each format refuses.
func TestMisfit(t *testing.T) {
	for _, tc := range []struct {
		to, delimiter string
		want, not     []string
	}{
		{"csvlite", "", []string{`index(v . "", ",")`, `index(k, ",")`, `index(k, "\n")`}, []string{`"="`}},
		{"csvlite", "semicolon", []string{`index(v . "", ";")`}, []string{`","`}},
		{"tsvlite", "pipe", []string{`index(v . "", "|")`}, []string{`index(v . "", "\t")`}},
		{"tsvlite", "", []string{`index(v . "", "\t")`, `index(k, "\r")`}, nil},
		{"tsv", "", []string{`index(k, "\t")`, `index(k, "\\")`}, []string{"index(v"}},
		{"dkvp", "", []string{`index(k, "=")`}, []string{`index(v . "", "=")`}},
		{"nidx", "", []string{`index(v . "", " ")`, `v . "" == ""`}, []string{"index(k"}},
		{"xtab", "", []string{`index(k, " ")`, `v . "" =~ "^ "`}, []string{`index(v . "", " ")`}},
		{"pprint", "", []string{`index(k, "\n")`, `index(v . "", "\n")`}, []string{`" "`}},
		{"dcf", "", []string{`index(k, ":")`, `k =~ "^#|`}, nil},
		{"recutils", "", []string{`k =~ "^[+]"`, `v . "" =~ "^\n|`}, nil},
		{"usv", "", []string{"\u241f"}, nil},
		{"asv", "", []string{`"\x1f"`}, nil},
	} {
		p := plan{Request: Request{Verb: Verb{Name: "cat"}, Flags: map[string]string{"output-delimiter": tc.delimiter}}, to: tc.to}
		got, needed := p.misfit()
		if !needed {
			t.Errorf("%s: no step", tc.to)
		}
		for _, text := range tc.want {
			if !strings.Contains(got, text) {
				t.Errorf("%s: %s is not in %s", tc.to, text, got)
			}
		}
		for _, text := range tc.not {
			if strings.Contains(got, text) {
				t.Errorf("%s: %s is in %s", tc.to, text, got)
			}
		}
	}
	for _, to := range []string{"csv", "json", "jsonl", "yaml", "dkvpx"} {
		if _, needed := (plan{Request: Request{Verb: Verb{Name: "cat"}}, to: to}).misfit(); needed {
			t.Errorf("%s holds any text", to)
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
