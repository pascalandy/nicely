package hunspell

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func zippedDocument(t *testing.T, content string) string {
	t.Helper()
	var data bytes.Buffer
	archive := zip.NewWriter(&data)
	part, err := archive.Create("content.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return data.String()
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	if got, err := os.ReadFile(path); err != nil || string(got) != want {
		t.Fatalf("%s holds %q, %v, want %q", path, got, err, want)
	}
}

func missing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s exists: %v", path, err)
	}
}

func TestFix(t *testing.T) {
	for _, tc := range []struct {
		name, text, stdout, stderr, want string
	}{
		{"two words", "a wrld wrld\nend\n", `a world world\nend\n`, `Line 1: wrld -> world\nLine 1: wrld -> world\n`, "a world world\nend\n"},
		{"no line end", "wrld", `world\n`, `Line 1: wrld -> world\n`, "world"},
		{"nothing to correct", "hello\r\n", `hello\r\n`, "", "hello\r\n"},
		{"rare word kept", "rare wrld\n", `rare world\n`, `Line 1: rare -> rare\nLine 1: wrld -> world\n`, "rare world\n"},
		{"cut output", "one wrld\ntwo\n", `one world\n`, `Line 1: wrld -> world\n`, ""},
		{"unreported change", "one wrld\ntwo\n", `one world\nTWO\n`, `Line 1: wrld -> world\n`, ""},
		{"missing change", "one wrld\n", `one wrld\n`, `Line 1: wrld -> world\n`, ""},
		{"line out of range", "wrld\n", `world\n`, `Line 9: wrld -> world\n`, ""},
		{"drifted report", "wrld\n", `world\n`, `Line one\n`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := write(t, filepath.Join(dir, "in.txt"), tc.text), filepath.Join(dir, "out.txt")
			fake(t, versionLine, loaded, "printf '"+tc.stdout+"'; printf '"+tc.stderr+"' >&2")
			call := provider.Call{Path: "hunspell fix", Args: []string{input, output}, Flags: map[string]string{"dry-run": "true"}, JSON: true, Printer: testPrinter(t)}
			if out := handleFix(t.Context(), call); len(out.Errors) != 0 {
				t.Fatalf("dry run: %+v", out)
			}
			missing(t, output)
			call.Flags = nil
			out := handleFix(t.Context(), call)
			holds(t, input, tc.text)
			if tc.want == "" {
				if v := registry(t).Decide(out); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
					t.Fatalf("got %+v", v)
				}
				missing(t, output)
				return
			}
			if len(out.Errors) != 0 {
				t.Fatalf("%+v", out)
			}
			holds(t, output, tc.want)
		})
	}
}

// saves acts as hunspell does: it appends each *word of the commands to the list after -p.
const saves = `while [ "$1" != -p ]; do shift; done; while IFS= read -r l; do case "$l" in '*'*) printf '%s\n' "${l#?}" >> "$2" ;; esac; done < "$file"`

func TestLearn(t *testing.T) {
	dir := t.TempDir()
	list := filepath.Join(dir, "names.txt")
	call := provider.Call{Path: "hunspell learn", Args: []string{list, "Zork", "Zork"}, JSON: true, Printer: testPrinter(t)}
	fake(t, versionLine, loaded, saves)
	if out := handleLearn(t.Context(), call); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
	holds(t, list, "Zork\n")

	// The old list has no line end, which makes hunspell join two words.
	write(t, list, "old")
	call.Args, call.Flags = []string{list, "old", "new"}, map[string]string{"force": "true"}
	out := handleLearn(t.Context(), call)
	if data, ok := out.Data.(fields); !ok || data["added_count"] != 1 || data["already_known_count"] != 1 {
		t.Fatalf("%+v", out)
	}
	holds(t, list, "old\nnew\n")

	for mode, want := range map[string]contract.Verdict{
		"exit 0": {Lead: contract.Runtime, Exit: contract.ExitRuntime},
		saves + "; echo 'error - iconv: UTF-8 -> X' >&2": {Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
	} {
		fake(t, versionLine, loaded, mode)
		call.Args = []string{list, "more"}
		if v := registry(t).Decide(handleLearn(t.Context(), call)); v != want {
			t.Fatalf("%s: %+v", mode, v)
		}
		holds(t, list, "old\nnew\n")
	}
}

func TestStagedInput(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, content, flag, suffix, staged string }{
		{"page.HTML", "<p>x</p>\n", " -H ", "/text", "<p>x</p>"},
		{"tool.1", ".x\n", " -n ", "/text", ".x"},
		{"letter.odt", zippedDocument(t, "<x>flat</x>\n"), " -O ", "/text.fodt", "<x>flat</x>"},
	} {
		input := write(t, filepath.Join(dir, tc.name), tc.content)
		fake(t, versionLine, loaded, `case " $* " in *'`+tc.flag+`'*) ;; *) exit 9 ;; esac; case "$file" in *`+tc.suffix+`) ;; *) exit 9 ;; esac; read -r l < "$file"; printf '%s\n' "$l"`)
		var stdout bytes.Buffer
		out := Provider.Handlers["hunspell list"](t.Context(), provider.Call{Path: "hunspell list", Args: []string{input}, Stdout: &stdout, Printer: testPrinter(t)})
		if len(out.Errors) != 0 || strings.TrimSpace(stdout.String()) != tc.staged {
			t.Fatalf("%s: %+v %q", tc.name, out, stdout.String())
		}
	}
}
