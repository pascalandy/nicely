package trafilatura

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/trafilatura/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestInputPaths(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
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
	t.Cleanup(func() { _ = os.Chmod("private", 0o600) })
	must(syscall.Mkfifo("pipe", 0o600))
	fake(t, `read -r line || exit 1
[ "$line" = article ] || exit 2
echo '{"text":"article"}'`)
	for _, validPath := range []string{"link/../page", "-page"} {
		for _, machine := range []bool{true, false} {
			var stdout bytes.Buffer
			call := provider.Call{
				Path:    "trafilatura extract",
				Args:    []string{validPath},
				Flags:   map[string]string{"format": "json"},
				JSON:    machine,
				Printer: testPrinter(t),
				Stdout:  &stdout,
			}
			result := extract(t.Context(), call)
			if got := registry(t).Decide(result); got.Exit != 0 {
				t.Fatalf("%s machine=%v: %+v", validPath, machine, got)
			}
			if machine && stdout.Len() != 0 {
				t.Fatalf("%s JSON mode wrote stdout: %q", validPath, stdout.String())
			}
		}
	}
	for _, badPath := range []string{"missing/../page", "parent", "pipe", "private"} {
		assertRefusal(t, provider.Call{
			Path:  "trafilatura extract",
			Args:  []string{badPath},
			Flags: map[string]string{"format": "json"},
		}, contract.Verdict{Lead: client.CodeInput, Exit: contract.ExitUsage}, dir)
	}
	must(os.Chmod("private", 0o600))
	for path, want := range map[string]string{"parent/page": "article\n", "page": "wrong\n", "-page": "article\n", "private": "private\n"} {
		data, err := os.ReadFile(path)
		must(err)
		if string(data) != want {
			t.Fatalf("changed %s", path)
		}
	}
}

func TestMissingLanguageDetector(t *testing.T) {
	for _, tc := range []struct {
		name, format, body string
		want               contract.Verdict
	}{
		{
			name:   "json-detector-missing",
			format: "json",
			body: `[ "$*" = "--json --target-language fr" ] || exit 3
echo 'WARNING:trafilatura.utils:Language detector not installed, skipping detection' >&2
echo '{"text":"Unfiltered text"}'`,
			want: contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman},
		},
		{
			name:   "text-detector-missing",
			format: "text",
			body: `/bin/cat >/dev/null
echo 'WARNING:trafilatura.utils:Language detector not installed, skipping detection' >&2
if [ "$1" = --json ]; then echo '{"text":"Unfiltered text"}'; else echo 'Unfiltered text'; fi`,
			want: contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman},
		},
		{
			name:   "markdown-detector-missing",
			format: "markdown",
			body: `/bin/cat >/dev/null
echo 'WARNING:trafilatura.utils:Language detector not installed, skipping detection' >&2
if [ "$1" = --json ]; then echo '{"text":"Unfiltered text"}'; else echo '**Unfiltered text**'; fi`,
			want: contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman},
		},
		{
			name:   "json-stderr-overflow",
			format: "json",
			body: `printf '%70000s\n' x >&2
echo '{"text":"Unfiltered text"}'`,
			want: contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime},
		},
		{
			name:   "text-stderr-overflow",
			format: "text",
			body: `/bin/cat >/dev/null
printf '%70000s\n' x >&2
if [ "$1" = --json ]; then echo '{"text":"Unfiltered text"}'; else echo 'Unfiltered text'; fi`,
			want: contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fake(t, tc.body)
			assertRefusal(t, provider.Call{
				Path:  "trafilatura extract",
				Args:  []string{"-"},
				Flags: map[string]string{"target-language": "fr", "format": tc.format},
				Stdin: strings.NewReader("<p>Unfiltered text</p>"),
			}, tc.want, dir)
		})
	}
}

func TestLanguageFailurePriority(t *testing.T) {
	const warning = `echo 'WARNING:trafilatura.utils:Language detector not installed, skipping detection' >&2; `
	const article = `if [ "$1" = --json ]; then echo '{"text":"article"}'; else echo article; fi`
	const oversized = `printf '{"text":"%8388608s"}\n' x`
	runtimeFailure := contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}
	missingDetector := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, tc := range []struct {
		name, format, body string
		want               contract.Verdict
	}{
		{"detector-only", "text", warning + article, missingDetector},
		{"crash-only", "text", "exit 4", runtimeFailure},
		{"oversize-only", "json", oversized, runtimeFailure},
		{"primary-crash", "text", `[ "$1" = --json ] || exit 4; ` + warning + article, runtimeFailure},
		{"validator-crash", "text", `[ "$1" != --json ] || exit 4; ` + warning + article, runtimeFailure},
		{"oversize-with-warning", "json", warning + oversized, runtimeFailure},
		{"malformed-with-warning", "json", warning + `echo '{'`, runtimeFailure},
		{"stderr-overflow-with-warning", "json", warning + `printf '%70000s' x >&2; ` + article, runtimeFailure},
		{"empty-with-warning", "json", warning, missingDetector},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			if err := os.WriteFile("page.html", []byte("<p>article</p>\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			fake(t, "/bin/cat >/dev/null\n"+tc.body)
			assertRefusal(t, provider.Call{
				Path:  "trafilatura extract",
				Args:  []string{"page.html"},
				Flags: map[string]string{"format": tc.format, "target-language": "fr"},
			}, tc.want, dir)
		})
	}
}

func TestDualProcessErrors(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		flags      map[string]string
		want       contract.Verdict
	}{
		{
			name:  "json-crash-beats-empty",
			body:  `if [ "$1" = --json ]; then exit 4; else /bin/cat >/dev/null; exit 0; fi`,
			flags: map[string]string{"format": "text"},
			want:  contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime},
		},
		{
			name: "json-detector-missing-beats-empty",
			body: `/bin/cat >/dev/null
if [ "$1" = --json ]; then echo 'WARNING:trafilatura.utils:Language detector not installed, skipping detection' >&2; echo '{"text":"x"}'; else exit 0; fi`,
			flags: map[string]string{"format": "text", "target-language": "fr"},
			want:  contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman},
		},
		{
			name:  "primary-crash-beats-json-empty",
			body:  `if [ "$1" = --json ]; then /bin/cat >/dev/null; exit 0; else exit 4; fi`,
			flags: map[string]string{"format": "markdown"},
			want:  contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fake(t, tc.body)
			assertRefusal(t, provider.Call{
				Path:  "trafilatura extract",
				Args:  []string{"-"},
				Flags: tc.flags,
				Stdin: strings.NewReader(strings.Repeat("<p>text</p>\n", 200)),
			}, tc.want, dir)
		})
	}
}
