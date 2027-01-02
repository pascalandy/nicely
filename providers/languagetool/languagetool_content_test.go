package languagetool

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestContentSensitiveReports(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("texts", 0o700); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "sample.txt", "This is is a test. Zzqxx.\n")
	writeSample(t, "pair.txt", "Das ist aktuell.\tThis is actual.\n")
	writeSample(t, "texts/a.txt", "This is is a.\n")
	writeSample(t, "texts/b.txt", "That is is b.\n")

	for _, tc := range []struct {
		name, mode, path string
		flags            map[string]string
		body             string
		count            int
		wants            []string
	}{
		{
			"unknown",
			"unknown",
			"sample.txt",
			nil,
			"printf '1.) Line 1, column 6, Rule ID: REPEAT\\n%s\\nUnknown words: [Zzqxx]\\n' '" + ltTime + "'",
			1,
			[]string{ltTime, "Unknown words: [Zzqxx]"},
		},
		{
			"bitext-mother",
			"bitext",
			"pair.txt",
			map[string]string{"mother": "de"},
			`case "$*" in *"-m de "*) printf '1.) Line 1, column 25, Rule ID: ACTUAL\n` + ltTime + `\n';; *) exit 1;; esac`,
			1,
			[]string{"Rule ID: ACTUAL", ltTime},
		},
		{
			"profile",
			"profile",
			"sample.txt",
			nil,
			"printf 'Analyze time: 10 ms\\nTesting 5827 rules\\nRule ID Time\\nTotal rule time: 5 ms\\n'",
			5827,
			[]string{"Analyze time: 10 ms", "Testing 5827 rules", "Rule ID Time", "Total rule time: 5 ms"},
		},
		{
			"analyze",
			"analyze",
			"sample.txt",
			nil,
			"printf '1.) Line 1, column 6, Rule ID: REPEAT\\n" + ltTime + "\\n'; printf '<S> This[DT]\\nDisambiguator log:\\n5679 rules activated for language English (US)\\n' >&2",
			1,
			[]string{"Rule ID: REPEAT", ltTime, "<S> This[DT]", "Disambiguator log:", "5679 rules activated for language English (US)"},
		},
		{
			"tree",
			"tree",
			"texts",
			nil,
			`for f do :; done; printf '1.) Line 1, column 6, Rule ID: REPEAT (%s)\n` + ltTime + `\n' "$f"`,
			2,
			[]string{`"texts/a.txt"` + "\n", `"texts/b.txt"` + "\n", "Rule ID: REPEAT (texts/a.txt)", "Rule ID: REPEAT (texts/b.txt)"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.body)
			call := provider.Call{Path: "languagetool " + tc.mode, Args: []string{tc.path}, Flags: tc.flags, Printer: testPrinter(t), JSON: true}
			out := read(t.Context(), call)
			data, ok := out.Data.(map[string]any)
			if !ok || registry(t).Decide(out).Exit != contract.ExitOK || data["count"] != tc.count {
				t.Fatalf("%s: %+v", tc.name, out)
			}
			report, _ := data["report"].(string)
			for _, want := range tc.wants {
				if !strings.Contains(report, want) {
					t.Fatalf("%s report missing %q: %q", tc.name, want, report)
				}
			}
		})
	}
}

func TestTreeSkipsNestedSymlinks(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("texts", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("outside-dir", 0o700); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "texts/valid.txt", "This is is valid.\n")
	writeSample(t, "outside-bin", "bad\x00")
	writeSample(t, "outside-dir/bin", "bad\x00")
	if err := os.Symlink(filepath.Join("..", "outside-bin"), "texts/file-link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "outside-dir"), "texts/dir-link"); err != nil {
		t.Fatal(err)
	}
	fake(t, `printf '1.) Line 1, column 6, Rule ID: REPEAT\n`+ltTime+`\n'`)
	call := provider.Call{Path: "languagetool tree", Args: []string{"texts"}, Printer: testPrinter(t)}
	for _, call.JSON = range []bool{false, true} {
		var buf bytes.Buffer
		call.Stdout = &buf
		out := read(t.Context(), call)
		data, ok := out.Data.(map[string]any)
		if !ok || registry(t).Decide(out).Exit != contract.ExitOK || data["count"] != 1 {
			t.Fatalf("json=%v: %+v", call.JSON, out)
		}
		report, _ := data["report"].(string)
		if !strings.Contains(report, `"texts/valid.txt"`) {
			t.Fatalf("report missing valid file: %q", report)
		}
		for _, forbidden := range []string{"file-link", "dir-link", "outside-bin", "outside-dir"} {
			if strings.Contains(report, forbidden) || strings.Contains(buf.String(), forbidden) {
				t.Fatalf("symlink leaked (%s): report=%q stdout=%q", forbidden, report, buf.String())
			}
		}
		if call.JSON && buf.Len() != 0 {
			t.Fatalf("json stdout not silent: %q", buf.String())
		}
		if !call.JSON && !strings.Contains(buf.String(), `"texts/valid.txt"`) {
			t.Fatalf("human stdout missing valid file: %q", buf.String())
		}
	}
}

func TestAnalyzeDiagnosticInFilename(t *testing.T) {
	t.Chdir(t.TempDir())
	const diagnostic = "'zz' is not a language code known to LanguageTool.txt"
	for _, path := range []string{diagnostic, "note\njava.lang.IllegalArgumentException: " + diagnostic} {
		writeSample(t, path, "This is is a test.\n")
		fake(t, `for f do :; done
printf 'Working on %s...\n<S> This[DT]\n5679 rules activated for language English (US)\n' "$f" >&2
printf '`+ltTime+`\n'`)
		call := provider.Call{Path: "languagetool analyze", Args: []string{path}, Printer: testPrinter(t), JSON: true}
		out := read(t.Context(), call)
		if registry(t).Decide(out).Exit != contract.ExitOK {
			t.Fatalf("filename mistaken for a diagnostic: %+v", out)
		}
	}
}
