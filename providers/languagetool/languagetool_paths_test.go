package languagetool

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestPartialPrereqs(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("empty", 0o700); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "note.txt", "This is a test.\n")
	writeSample(t, "blank.txt", "   \n\n")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	ltScript := `if [ "$1" = "--version" ]; then echo "LanguageTool version 6.8"; exit 0; fi
exit 0`
	envs := map[string]map[string]string{
		"java-only":         {"java": "echo 'openjdk 27.0.1.1'"},
		"languagetool-only": {"languagetool": ltScript},
	}
	cases := []struct {
		name string
		call provider.Call
	}{
		{"languages", provider.Call{Path: "languagetool languages"}},
		{"check", provider.Call{Path: "languagetool check", Args: []string{"note.txt"}}},
		{"empty-tree", provider.Call{Path: "languagetool tree", Args: []string{"empty"}}},
		{"blank-lines", provider.Call{Path: "languagetool lines", Args: []string{"blank.txt"}}},
	}
	for envName, bins := range envs {
		t.Run(envName, func(t *testing.T) {
			fakeBins(t, bins)
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					call := tc.call
					call.Printer = testPrinter(t)
					refuse(t, call, want)
				})
			}
		})
	}
}

func TestPathEdgeCases(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("real/sub", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("real/dir", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("-texts", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/sub", "link"); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "real/note.txt", "This is is a test.\n")
	writeSample(t, "real/dir/a.txt", "This is is a test.\n")
	writeSample(t, "-note.txt", "This is is a test.\n")
	writeSample(t, "-texts/a.txt", "This is is a test.\n")
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}

	for _, tc := range []struct {
		mode, path string
	}{
		{"check", "missing/../real/note.txt"},
		{"tree", "missing/../real/dir"},
		{"lines", "missing/../real/note.txt"},
	} {
		t.Run("missing-parent-"+tc.mode, func(t *testing.T) {
			fake(t, "exit 1")
			call := provider.Call{Path: "languagetool " + tc.mode, Args: []string{tc.path}, Printer: testPrinter(t)}
			refuse(t, call, usage)
		})
	}

	for _, tc := range []struct {
		name, mode, path, body, want string
		count                        int
	}{
		{"check-symlink-dotdot", "check", "link/../note.txt", `[ "$file" = "link/../note.txt" ] || exit 1; echo '{"language":{"code":"en"},"matches":[{"offset":5,"length":5,"message":"Repeated word","rule":{"id":"REPEAT"},"replacements":[{"value":"is"}]}]}'`, "Repeated word", 1},
		{"check-dash", "check", "-note.txt", `[ "$file" = "./-note.txt" ] || exit 1; echo '{"language":{"code":"en"},"matches":[{"offset":5,"length":5,"message":"Repeated word","rule":{"id":"REPEAT"},"replacements":[{"value":"is"}]}]}'`, "Matches found: 1", 1},
		{"tree-symlink-dotdot", "tree", "link/../dir", `[ "$file" = "link/../dir/a.txt" ] || exit 1; echo '` + ltTime + `'`, "link/../dir/a.txt", 0},
		{"tree-dash", "tree", "-texts", `[ "$file" = "./-texts/a.txt" ] || exit 1; echo '` + ltTime + `'`, "-texts/a.txt", 0},
		{"lines-symlink-dotdot", "lines", "link/../note.txt", `echo '1.) Line 1, column 6, Rule ID: REPEAT'`, "Line 1, column", 1},
		{"lines-dash", "lines", "-note.txt", `echo '1.) Line 1, column 6, Rule ID: REPEAT'`, "Line 1, column", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "for file do :; done\n"+tc.body)
			call := provider.Call{Path: "languagetool " + tc.mode, Args: []string{tc.path}, Printer: testPrinter(t)}
			for _, call.JSON = range []bool{false, true} {
				var buf bytes.Buffer
				call.Stdout = &buf
				out := read(t.Context(), call)
				data, ok := out.Data.(map[string]any)
				if !ok || registry(t).Decide(out).Exit != contract.ExitOK || data["count"] != tc.count {
					t.Fatalf("json=%v: %+v", call.JSON, out)
				}
				if call.JSON && buf.Len() != 0 {
					t.Fatalf("json stdout not silent: %q", buf.String())
				}
				if !call.JSON && !strings.Contains(buf.String(), tc.want) {
					t.Fatalf("human stdout %q missing %q", buf.String(), tc.want)
				}
			}
		})
	}
}

func TestEmptyInputs(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("empty", 0o700); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "empty.txt", "")
	writeSample(t, "blank.txt", "  \n\t\n")
	fake(t, ":")
	for _, tc := range []struct {
		name, mode, path string
	}{
		{"tags-empty", "tags", "empty.txt"},
		{"apply-empty", "apply", "empty.txt"},
		{"lines-empty", "lines", "empty.txt"},
		{"lines-blank", "lines", "blank.txt"},
		{"tree-empty", "tree", "empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			call := provider.Call{Path: "languagetool " + tc.mode, Args: []string{tc.path}, Printer: testPrinter(t)}
			for _, call.JSON = range []bool{false, true} {
				var buf bytes.Buffer
				call.Stdout = &buf
				out := read(t.Context(), call)
				data, ok := out.Data.(map[string]any)
				if !ok || registry(t).Decide(out).Exit != contract.ExitOK || data["count"] != 0 || data["report"] != "" {
					t.Fatalf("json=%v: %+v", call.JSON, out)
				}
				if call.JSON && buf.Len() != 0 {
					t.Fatalf("json stdout not silent: %q", buf.String())
				}
			}
		})
	}
}
