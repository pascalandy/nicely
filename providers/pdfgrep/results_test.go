package pdfgrep

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/pdfgrep/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

func TestResults(t *testing.T) {
	files(t)
	for _, tc := range []struct {
		name, verb, script string
		flags              flags
		paths              []string
		want               fields
		text               string
	}{
		{
			"lines", "search", `printf 'a.pdf\0001\037One\nb.pdf\0002\037Two\n'`, nil,
			[]string{"a.pdf", "b.pdf"},
			fields{"count": 2, "files_matched": 2, "context_lines": 0, "first_page": 1, "lines": []client.Line{{File: "a.pdf", Page: 1, Text: "One"}, {File: "b.pdf", Page: 2, Text: "Two"}}},
			"a.pdf:1: One\nb.pdf:2: Two\n",
		},
		{
			"context", "search", `case "$all" in *' -B 1'*) printf 'a.pdf\0003-3-4\na.pdf\0003\037One\001\n--\n--\na.pdf\0004\037Two\n' ;; *) printf 'a.pdf\0003\037One\001\n--\na.pdf\0004\037Two\n' ;; esac`,
			flags{"before": "1"},
			[]string{"a.pdf"},
			fields{"count": 2, "files_matched": 1, "context_lines": 1, "first_page": 3, "lines": []client.Line{{File: "a.pdf", Page: 3, Text: "3-4", Context: true}, {File: "a.pdf", Page: 3, Text: "One\x01\n--"}, {File: "a.pdf", Page: 4, Text: "Two"}}},
			"a.pdf-3- 3-4\na.pdf:3: One\ufffd --\na.pdf:4: Two\n",
		},
		{
			"match over a line break", "search", `printf 'a.pdf\0001\037One\n--\n'`, nil,
			[]string{"a.pdf"},
			fields{"count": 1, "files_matched": 1, "context_lines": 0, "first_page": 1, "lines": []client.Line{{File: "a.pdf", Page: 1, Text: "One\n--"}}},
			"a.pdf:1: One --\n",
		},
		{
			"no line of context", "search", `case "$all" in *' -A '*) exit 9 ;; esac; printf 'a.pdf\0001\037One\n--\n'`,
			flags{"after": "0"},
			[]string{"a.pdf"},
			fields{"count": 1, "files_matched": 1, "context_lines": 0, "first_page": 1, "lines": []client.Line{{File: "a.pdf", Page: 1, Text: "One\n--"}}},
			"a.pdf:1: One --\n",
		},
		{
			"labels", "matches", `printf 'a.pdf\000A:1-b\037One\n'`,
			flags{"page-labels": "true"},
			[]string{"a.pdf"},
			fields{"count": 1, "files_matched": 1, "lines": []client.Line{{File: "a.pdf", Label: "A:1-b", Text: "One"}}},
			"a.pdf:A:1-b: One\n",
		},
		{
			"order in a folder", "matches", `printf 'docs/z.pdf\0001\037One\ndocs/b.pdf\0002\037Two\n'`,
			flags{"recursive": "true"},
			[]string{"docs"},
			fields{"count": 2, "files_matched": 2, "first_page": 2, "lines": []client.Line{{File: "docs/b.pdf", Page: 2, Text: "Two"}, {File: "docs/z.pdf", Page: 1, Text: "One"}}},
			"docs/b.pdf:2: Two\ndocs/z.pdf:1: One\n",
		},
		{
			"dash", "count", `printf './-c.pdf\0002\na.pdf\0000\n'`, nil,
			[]string{"-c.pdf", "a.pdf"},
			fields{"count": 2, "files_searched": 2, "files_matched": 1, "files": []client.FileCount{{File: "-c.pdf", Count: 2}, {File: "a.pdf"}}},
			"-c.pdf: 2\na.pdf: 0\n",
		},
		{
			"pages", "pages", `printf 'a.pdf\0002\0373\n'`, nil,
			[]string{"a.pdf"},
			fields{"count": 3, "pages_matched": 1, "files_matched": 1, "pages": []client.PageCount{{File: "a.pdf", Page: 2, Count: 3}}},
			"a.pdf:2: 3\n",
		},
		{
			"page labels", "pages", `printf 'a.pdf\000i\037v\0373\n'`,
			flags{"page-labels": "true"},
			[]string{"a.pdf"},
			fields{"count": 3, "pages_matched": 1, "files_matched": 1, "pages": []client.PageCount{{File: "a.pdf", Label: "i\x1fv", Count: 3}}},
			"a.pdf:i\ufffdv: 3\n",
		},
		{"files", "files", `printf 'docs//b.pdf\000docs//a\nb.pdf\000'`, flags{"recursive": "true"}, []string{"docs/"}, fields{"count": 2, "files": []string{"docs/a\nb.pdf", "docs/b.pdf"}}, "docs/a b.pdf\ndocs/b.pdf\n"},
		{"without", "without", `printf 'b.pdf\000'; exit 1`, nil, []string{"a.pdf", "b.pdf"}, fields{"count": 1, "files": []string{"b.pdf"}}, "b.pdf\n"},
		{"without none", "without", ``, nil, []string{"a.pdf"}, fields{"count": 0, "files": []string{}}, "No file without a match.\n"},
		{"found", "check", ``, nil, []string{"a.pdf"}, fields{"found": true}, "Found.\n"},
		{"no match", "search", `exit 1`, nil, []string{"a.pdf"}, fields{"count": 0, "files_matched": 0, "context_lines": 0, "lines": []client.Line{}}, "No match.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool(t, tc.script)
			call := newCall(t, tc.verb, tc.flags, nil, append([]string{"x"}, tc.paths...)...)
			var stdout bytes.Buffer
			call.JSON, call.Stdout = false, &stdout
			v, data := run(t, call)
			for key, value := range map[string]any{"problems": []client.Problem{}, "paths_unreadable": 0, "pages_unreadable": 0, "files_without_text": 0} {
				tc.want[key] = value
			}
			if v.Exit != 0 || !reflect.DeepEqual(data, tc.want) || stdout.String() != tc.text {
				t.Errorf("%+v\n got %v\nwant %v\n%q", v, data, tc.want, stdout.String())
			}
		})
	}
}

func TestProblems(t *testing.T) {
	files(t)
	const stderr = `printf 'pdfgrep: Could not open docs/bad.pdf\npdfgrep: docs/no: Permission denied\npdfgrep: Could not search in page 3 of docs/a.pdf\npdfgrep: File does not contain text: docs/s.pdf\n' >&2; `
	want := []client.Problem{{File: "docs/bad.pdf", Kind: "unreadable"}, {File: "docs/no", Kind: "unreadable"}, {File: "docs/a.pdf", Page: 3, Kind: "unreadable_page"}, {File: "docs/s.pdf", Kind: "no_text"}}
	for verb, script := range map[string]string{
		"search": stderr + "exit 1",
		"count":  stderr + `printf 'docs/a.pdf\0000\n'; exit 1`,
		// -q stays silent about a page, so the count names it.
		"check": `case "$all" in *' -c '*) ` + stderr + `printf 'docs/a.pdf\0000\n';; esac; exit 1`,
	} {
		tool(t, script)
		call := newCall(t, verb, flags{"recursive": "true"}, nil, "x", "docs")
		var stdout bytes.Buffer
		call.JSON, call.Stdout = false, &stdout
		v, data := run(t, call)
		if v.Exit != 0 || !reflect.DeepEqual(data["problems"], want) || data["paths_unreadable"] != 2 || data["pages_unreadable"] != 1 || data["files_without_text"] != 1 ||
			!strings.HasSuffix(stdout.String(), "No match.\nFiles or folders not searched, because they do not open: 2.\nPages not searched, because they are damaged: 1.\nFiles without text in the searched pages, such as scans: 1.\n") {
			t.Errorf("%s: %+v %v %q", verb, v, data, stdout.String())
		}
	}
}

// TestSameFile names one file in two ways that pdfgrep receives as the same path.
func TestSameFile(t *testing.T) {
	files(t)
	if err := os.WriteFile("-a.pdf", []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tool(t, `printf './-a.pdf\0003\n./-a.pdf\0003\n'`)
	if _, data := run(t, newCall(t, "count", nil, nil, "x", "-a.pdf", "./-a.pdf")); data["count"] != 6 {
		t.Errorf("got %v", data)
	}
	tool(t, `printf './-a.pdf\0003\n'`)
	refuses(t, newCall(t, "count", nil, nil, "x", "-a.pdf", "./-a.pdf"), contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}, ".")
}
