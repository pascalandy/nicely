package trafilatura

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer("en")
}

func registry(t *testing.T) contract.Registry {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	return m.Registry()
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fake(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Trafilatura 2.4.0'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "trafilatura"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, body, format string
		code               contract.Code
		exit               int
	}{
		{"missing", "", "", contract.PrereqMissing, 78},
		{"input", "exit 0", "", "TRAFILATURA_INPUT", 2},
		{"empty", "exit 0", "", "TRAFILATURA_EMPTY", 2},
		{"blank", "echo '   '", "", "TRAFILATURA_EMPTY", 2},
		{"empty-json", `echo '{"text":" "}'`, "json", "TRAFILATURA_EMPTY", 2},
		{"invalid", "exit 4", "pdf", contract.UsageInvalid, 2},
		{"conflict", "exit 4", "", contract.UsageInvalid, 2},
		{"empty-xml", "echo '<doc><main/><comments>comment</comments></doc>'", "xml", "TRAFILATURA_EMPTY", 2},
		{"empty-tei", `echo '<TEI><text><body><div type="entry"/><div type="comments">comment</div></body></text></TEI>'`, "xmltei", "TRAFILATURA_EMPTY", 2},
		{"empty-html", `echo '<html><body><section class="comments">comment</section></body></html>'`, "html", "TRAFILATURA_EMPTY", 2},
		{"empty-csv", "echo '" + csvRow("null") + "'", "csv", "TRAFILATURA_EMPTY", 2},
		{"comments-text", commentsOnly, "text", "TRAFILATURA_EMPTY", 2},
		{"comments-markdown", commentsOnly, "markdown", "TRAFILATURA_EMPTY", 2},
		{"short-csv", "echo 'one'", "csv", contract.Runtime, 1},
		{"extra-csv", "echo '" + csvRow("a") + "\n" + csvRow("b") + "'", "csv", contract.Runtime, 1},
		{"quoted-csv", `echo '"open'`, "csv", contract.Runtime, 1},
		{"partial-xml", "echo '<doc><main>text'", "xml", contract.Runtime, 1},
		{"partial-tei", "echo '<TEI><text>'", "xmltei", contract.Runtime, 1},
		{"partial-html", "echo '<html><body>text'", "html", contract.Runtime, 1},
		{"junk-xml", "echo '<doc><main>text</main></doc>junk'", "xml", contract.Runtime, 1},
		{"junk-tei", `echo '<TEI><text><body><div type="entry">text</div></body></text></TEI>junk'`, "xmltei", contract.Runtime, 1},
		{"junk-html", "echo '<html><body>text</body></html>junk'", "html", contract.Runtime, 1},
		{"encoding", `printf '\377'`, "markdown", contract.Runtime, 1},
		{"limit", "printf '%8388609s' x", "text", contract.Runtime, 1},
		{"failure", "exit 4", "", contract.Runtime, 1},
		{"malformed", "echo '{'", "json", contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir())
			if tc.body != "" {
				fake(t, tc.body)
			}
			path := "-"
			if tc.name == "input" {
				path = filepath.Join(t.TempDir(), "absent")
			}
			for _, machine := range []bool{false, true} {
				call := provider.Call{Path: "trafilatura extract", JSON: machine, Args: []string{path}, Flags: map[string]string{"format": tc.format}, Printer: testPrinter(t)}
				if tc.name == "conflict" {
					call.Flags["precision"] = "true"
					call.Flags["recall"] = "true"
				}
				result := extract(t.Context(), call)
				if tc.name == "invalid" && (len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Message, "--format") || !strings.Contains(result.Errors[0].Hint, "xmltei")) {
					t.Fatalf("%+v", result)
				}
				got := registry(t).Decide(result)
				if got.Lead != tc.code || int(got.Exit) != tc.exit {
					t.Fatalf("got %+v", got)
				}
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		marker := filepath.Join(t.TempDir(), "started")
		fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want}, func(ctx context.Context) contract.Outcome {
			return extract(ctx, provider.Call{Path: "trafilatura extract", Args: []string{"-"}, JSON: true, Printer: testPrinter(t)})
		})
	}
}

const commentsOnly = `if [ "$1" = --json ]; then echo '{"text":"","comments":"reply"}'; else echo reply; fi`

func csvRow(text string) string {
	return strings.Repeat("null\t", 7) + text + "\treply" + strings.Repeat("\tnull", 9)
}

func TestFormats(t *testing.T) {
	for format, content := range map[string]string{
		"text": "café", "markdown": "**café**", "json": `{"text":"café"}`,
		"xml": "<doc><main>café</main></doc>", "xmltei": `<TEI><text><body><div type="entry">café</div></body></text></TEI>`,
		"html": "<html><body>café</body></html>", "csv": csvRow("café"),
	} {
		t.Run(format, func(t *testing.T) {
			flags := map[string]string{"format": format, "links": "true", "images": "true", "formatting": "true", "with-metadata": "true"}
			focus := "precision"
			if format == "markdown" {
				focus = "recall"
			}
			flags[focus] = "true"
			args := "--links --images --formatting --with-metadata --" + focus
			if format != "text" {
				args = "--" + format + " " + args
			}
			fake(t, `read -r line || exit 1
[ "$line" = "<html>" ] || exit 2
if [ "$1" = --json ] && [ "`+format+`" != json ]; then echo '{"text":"café"}'; exit; fi
[ "$*" = "`+args+`" ] || exit 3
echo '`+content+`'`)
			for _, machine := range []bool{true, false} {
				var stdout bytes.Buffer
				call := provider.Call{Path: "trafilatura extract", Args: []string{"-"}, Flags: flags, JSON: machine, Printer: testPrinter(t), Stdin: strings.NewReader("<html>\n"), Stdout: &stdout}
				result := extract(t.Context(), call)
				data, ok := result.Data.(map[string]any)
				want := content + "\n"
				if !ok || data["content"] != want || data["bytes"] != len(want) || data["format"] != format || (!machine && stdout.String() != want) {
					t.Fatalf("%+v stdout=%q", result, stdout.String())
				}
			}
		})
	}
}

func TestInputPaths(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll("parent/child", 0o700))
	must(os.Symlink("parent/child", "link"))
	must(os.WriteFile("parent/page", []byte("article\n"), 0o600))
	must(os.WriteFile("page", []byte("wrong\n"), 0o600))
	must(os.WriteFile("-page", []byte("article\n"), 0o600))
	must(os.WriteFile("private", []byte("private\n"), 0o000))
	must(syscall.Mkfifo("pipe", 0o600))
	fake(t, `read -r line || exit 1
[ "$line" = article ] || exit 2
echo '{"text":"article"}'`)
	for _, machine := range []bool{true, false} {
		for _, path := range []string{"link/../page", "-page", "missing/../page", "parent", "pipe", "private"} {
			if path == "private" && os.Geteuid() == 0 {
				continue
			}
			var stdout bytes.Buffer
			call := provider.Call{Path: "trafilatura extract", Args: []string{path}, Flags: map[string]string{"format": "json"}, JSON: machine, Printer: testPrinter(t), Stdout: &stdout}
			result := extract(t.Context(), call)
			got := registry(t).Decide(result)
			if path == "link/../page" || path == "-page" {
				if got.Exit != 0 {
					t.Fatalf("%s: %+v", path, got)
				}
			} else if got.Lead != "TRAFILATURA_INPUT" || got.Exit != 2 {
				t.Fatalf("%s: %+v", path, got)
			}
		}
	}
	must(os.Chmod("private", 0o600))
	for path, want := range map[string]string{"parent/page": "article\n", "page": "wrong\n", "-page": "article\n", "private": "private\n"} {
		data, err := os.ReadFile(path)
		must(err)
		if string(data) != want {
			t.Fatalf("changed %s", path)
		}
	}
	entries, err := os.ReadDir(dir)
	must(err)
	if len(entries) != 6 {
		t.Fatalf("unexpected files: %v", entries)
	}
}

func TestMissingLanguageDetector(t *testing.T) {
	fake(t, `[ "$*" = "--json --target-language fr" ] || exit 3
echo 'WARNING:trafilatura.utils:Language detector not installed, skipping detection' >&2
echo '{"text":"Unfiltered text"}'`)
	call := provider.Call{Path: "trafilatura extract", Args: []string{"-"}, Flags: map[string]string{"target-language": "fr", "format": "json"}, Printer: testPrinter(t), JSON: true, Stdin: strings.NewReader("<p>Unfiltered text</p>")}
	got := extract(t.Context(), call)
	if registry(t).Decide(got).Exit != 78 || len(got.Errors) != 1 || got.Errors[0].Code != contract.PrereqMissing || got.Data != nil {
		t.Fatal(got)
	}
}
