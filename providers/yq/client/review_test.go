package client

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestRepeatedKey(t *testing.T) {
	for text, want := range map[string]string{
		"a: 1\na: 2\n": "a", `{"b":[{"a":1,"a":2}]}`: "a", "a: 1\n---\nb: 1\nb: 2\n": "b",
		"a: 1\nb: {a: 1}\n": "", "1: x\n\"1\": y\n": "", "a: [\n": "", "": "",
	} {
		if got := repeatedKey([]byte(text)); got != want {
			t.Errorf("%q: got %q", text, got)
		}
	}
}

func TestRepeatedJSON(t *testing.T) {
	for text, want := range map[string]string{
		`{"a":1,"a":2}`: "a", "{\"a\":1,\"a\":2}\n{\"b\":3}\n": "a", "{\"a\":1}\n{\"a\":2}\n": "", `{"a":{"a":1},"b":["a","a"]}`: "",
		`{"b":[{"c":{"d":1,"d":2}}]}`: "d", `{"a":"a","c":"a"}`: "", `[{"a":1},{"a":1}]`: "", `{"a":[],"a":1}`: "a", `{"a":`: "", `"a" "a"`: "",
	} {
		if got := repeatedJSON([]byte(text)); got != want {
			t.Errorf("%s: got %q", text, got)
		}
	}
}

func TestRepeatedLine(t *testing.T) {
	for _, tc := range []struct {
		text     string
		sections bool
		want     string
	}{
		{"a = 1\na = 2\n", false, "a"},
		{"a 1\na:2\n", false, "a"},
		{"a=1 \\\na=2\nb=1\n", false, ""},
		{"! a=1\n# a=1\na=1\n", false, ""},
		{"[s]\na = 1\na = 2\n", true, "a"},
		{"a = 1\n[s]\na = 1\n[t]\na = 1\n", true, ""},
		{"[s]\nb c = 1\nb c = 2\n", true, "b c"},
	} {
		if got := repeatedLine(tc.text, tc.sections); got != tc.want {
			t.Errorf("%q: got %q", tc.text, got)
		}
	}
}

func TestOneName(t *testing.T) {
	for _, tc := range []struct {
		text, format, separator string
		refused                 bool
	}{
		{"a,b,a\n", "csv", "", true},
		{"\ufeffa,b\n1,2\n", "csv", "", false},
		{"a;a\n", "csv", ";", true},
		{"a;a\n", "csv", "", false},
		{"a\tb\ta\n", "tsv", "", true},
		{"", "csv", "", false},
	} {
		if err := oneName("x", []byte(tc.text), tc.format, tc.separator); (err != nil) != tc.refused {
			t.Errorf("%q: %v", tc.text, err)
		}
	}
}

func TestShellWhole(t *testing.T) {
	for text, want := range map[string]bool{
		"a=1\n": true, "a='x y'\nb_c=\n": true, `a='it'"'"'s'` + "\n": true, "a='x\ny'\n": true,
		"a='hel": false, "a=1": false, "a='x\n": false, "a=x y\n": false, "a=$(x)\n": false, "": false, "x\n": false,
	} {
		if shellWhole([]byte(text)) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

func TestLikeLines(t *testing.T) {
	for _, tc := range [][3]string{{"a\nb\n", "x\r\ny\r\n", "a\r\nb\r\n"}, {"a\r\nb\n", "x\r\n", "a\r\nb\r\n"}, {"a\n", "x\r\ny\n", "a\n"}, {"a\n", "x", "a\n"}} {
		if got := likeLines([]byte(tc[0]), []byte(tc[1])); string(got) != tc[2] {
			t.Errorf("%q: got %q", tc, got)
		}
	}
}

// TestDirective reads the version line that yq keeps.
func TestDirective(t *testing.T) {
	for text, want := range map[string]int{"%YAML 1.2\n---\na: 1\n": 1, "# c\n\n%YAML 1.2 # d\n---\na: 1\n": 1, "a: 1\n...\n%YAML 1.2\n---\nb: 1\n": 2} {
		if nodes, err := parseYAML([]byte(text)); err != nil || len(nodes) != want {
			t.Errorf("%q: got %v, %v", text, nodes, err)
		}
	}
}

// TestCodesOfCSV checks that a CSV input gets the step that keeps its codes, and that YAML does not.
func TestCodesOfCSV(t *testing.T) {
	c := fakeYQ(t, `for a in "$@"; do case "$a" in --expression=*) printf '"%s"\0' "${a#*=}" | /usr/bin/tr '\n"' '  ' | /usr/bin/sed 's/^ /"/; s/ \x00$/"\x00/';; esac; done`)
	for name, want := range map[string]bool{"in.csv": true, "in.tsv": true, "in.yaml": false} {
		in := filepath.Join(t.TempDir(), name)
		put(t, in, "a\n1\n")
		values, err := c.Query(t.Context(), provider.Call{Path: "yq query"}, Request{Expression: ".x", Inputs: []string{in}})
		if err != nil || len(values) != 1 || strings.Contains(string(values[0]), "with(.[][]") != want || !strings.Contains(string(values[0]), ".x") {
			t.Errorf("%s: %s, %v", name, values, err)
		}
	}
}

// TestLargeInput uses a file without content, because only its size counts.
func TestLargeInput(t *testing.T) {
	in := filepath.Join(t.TempDir(), "in.yaml")
	put(t, in, "")
	if err := os.Truncate(in, maxInput+1); err != nil {
		t.Fatal(err)
	}
	var invalid *InvalidInputError
	if _, err := readInput(in, "yaml"); !errors.As(err, &invalid) {
		t.Fatalf("got %v", err)
	}
}
