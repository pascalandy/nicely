package trafilatura

import (
	"bytes"
	"context"
	"io/fs"
	"maps"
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

func fake(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'Trafilatura 2.4.0'; exit 0; fi\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "trafilatura"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func fakeRaw(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "trafilatura"), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
}

func csvRow(text string) string {
	return strings.Repeat("null\t", 7) + text + "\treply" + strings.Repeat("\tnull", 9)
}

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestFormats(t *testing.T) {
	for format, content := range map[string]string{
		"text":     "café",
		"markdown": "**café**",
		"json":     `{"text":"café"}`,
		"xml":      "<doc><main>café</main></doc>",
		"xmltei":   `<TEI><text><body><div type="entry">café</div></body></text></TEI>`,
		"html":     "<html><body>café</body></html>",
		"csv":      csvRow("café"),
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
echo 'DependencyWarning: SOCKS support in urllib3 requires PySocks' >&2
if [ "$1" = --json ] && [ "`+format+`" != json ]; then echo '{"text":"café"}'; exit; fi
[ "$*" = "`+args+`" ] || exit 3
echo '`+content+`'`)
			for _, machine := range []bool{true, false} {
				var stdout bytes.Buffer
				call := provider.Call{
					Path:    "trafilatura extract",
					Args:    []string{"-"},
					Flags:   maps.Clone(flags),
					JSON:    machine,
					Printer: testPrinter(t),
					Stdin:   strings.NewReader("<html>\n"),
					Stdout:  &stdout,
				}
				result := extract(t.Context(), call)
				got := registry(t).Decide(result)
				if got.Exit != 0 {
					t.Fatalf("machine=%v exit=%d result=%+v", machine, got.Exit, result)
				}
				data, ok := result.Data.(map[string]any)
				want := content + "\n"
				if !ok || data["content"] != want || data["bytes"] != len(want) || data["format"] != format {
					t.Fatalf("machine=%v data=%+v", machine, result.Data)
				}
				if machine && stdout.Len() != 0 {
					t.Fatalf("JSON mode wrote stdout: %q", stdout.String())
				}
				if !machine && stdout.String() != want {
					t.Fatalf("human mode stdout=%q want=%q", stdout.String(), want)
				}
			}
		})
	}
}

func TestFormatEdgeCases(t *testing.T) {
	csvQuoted := strings.Repeat("null\t", 7) + "\"He said \"\"hi\"\"\nnext line\"\tnull" + strings.Repeat("\tnull", 9) + "\r"
	for _, tc := range []struct {
		name, format, body string
	}{
		{"csv-quoted", "csv", csvQuoted},
		{"html-void-and-entities", "html", `<html><body><h1>A &amp; B</h1><p>Line<br/>Two</p><img src="https://example.com/a.jpg" alt="A"/></body></html>`},
		{"html-nested-body", "html", `<html><body><p>before</p><body>inner</body><p>after</p></body></html>`},
		{"xml-procinst", "xml", `<?xml version="1.0"?><doc><main><p>hello</p></main><comments/></doc>`},
		{"tei-with-comments", "xmltei", `<TEI><text><body><div type="entry"><p>body</p></div><div type="comments"><p>reply</p></div></body></text></TEI>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, `printf '%s\n' '`+tc.body+`'`)
			for _, machine := range []bool{true, false} {
				var stdout bytes.Buffer
				call := provider.Call{
					Path:    "trafilatura extract",
					Args:    []string{"-"},
					Flags:   map[string]string{"format": tc.format},
					JSON:    machine,
					Printer: testPrinter(t),
					Stdin:   strings.NewReader("<html></html>"),
					Stdout:  &stdout,
				}
				result := extract(t.Context(), call)
				if v := registry(t).Decide(result); v.Exit != 0 {
					t.Fatalf("machine=%v got=%+v", machine, v)
				}
				if machine && stdout.Len() != 0 {
					t.Fatalf("JSON mode wrote stdout: %q", stdout.String())
				}
				if !machine && stdout.String() != tc.body+"\n" {
					t.Fatalf("human stdout=%q want=%q", stdout.String(), tc.body+"\n")
				}
			}
		})
	}
}

func TestSanitizedEnv(t *testing.T) {
	stripped := []string{
		"PYTHONWARNINGS", "PYTHONPATH", "PYTHONSTARTUP", "PYTHONHOME",
		"PYTHONUSERBASE", "PYTHONINSPECT", "PYTHONDEVMODE", "PYTHONFAULTHANDLER",
		"PYTHONCASEOK", "PYTHONOPTIMIZE", "PYTHONBREAKPOINT", "PYTHONMALLOC",
		"PYTHONHASHSEED", "http_proxy", "https_proxy", "all_proxy",
		"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY",
	}
	for _, name := range stripped {
		t.Setenv(name, "poison-"+name)
	}
	t.Setenv("PYTHONIOENCODING", "ascii")
	t.Setenv("PYTHONUTF8", "0")

	var checkLines strings.Builder
	for _, name := range stripped {
		checkLines.WriteString(`[ -z "${` + name + `+x}" ] || { echo "leaked ` + name + `" >&2; exit 41; }` + "\n")
	}
	checkLines.WriteString(`[ "$PYTHONIOENCODING" = "utf-8" ] || exit 42` + "\n")
	checkLines.WriteString(`[ "$PYTHONUTF8" = "1" ] || exit 43` + "\n")
	checkLines.WriteString(`if [ "$1" = --version ]; then echo 'Trafilatura 2.4.0'; exit 0; fi` + "\n")
	checkLines.WriteString(`echo '{"text":"clean"}'` + "\n")

	fakeRaw(t, checkLines.String())
	for _, machine := range []bool{true, false} {
		var stdout bytes.Buffer
		call := provider.Call{
			Path:    "trafilatura extract",
			Args:    []string{"-"},
			Flags:   map[string]string{"format": "json"},
			JSON:    machine,
			Printer: testPrinter(t),
			Stdin:   strings.NewReader("<p>ok</p>"),
			Stdout:  &stdout,
		}
		result := extract(t.Context(), call)
		if v := registry(t).Decide(result); v.Exit != 0 {
			t.Fatalf("machine=%v failed sanitized env check: %+v", machine, result)
		}
		if machine && stdout.Len() != 0 {
			t.Fatalf("JSON mode wrote stdout: %q", stdout.String())
		}
	}
}

func TestCancellation(t *testing.T) {
	for _, machine := range []bool{true, false} {
		for signal, want := range map[syscall.Signal]contract.Verdict{
			syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
			syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
		} {
			marker := filepath.Join(t.TempDir(), "started")
			fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
			var stdout bytes.Buffer
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want}, func(ctx context.Context) contract.Outcome {
				return extract(ctx, provider.Call{
					Path:    "trafilatura extract",
					Args:    []string{"-"},
					JSON:    machine,
					Printer: testPrinter(t),
					Stdout:  &stdout,
				})
			})
			if stdout.Len() != 0 {
				t.Fatalf("machine=%v signal=%v wrote stdout: %q", machine, signal, stdout.String())
			}
		}
	}
}
