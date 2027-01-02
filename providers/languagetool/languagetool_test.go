package languagetool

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

func testPrinter(t *testing.T) *i18n.Printer { return localizedPrinter(t, "en") }
func localizedPrinter(t *testing.T, locale string) *i18n.Printer {
	t.Helper()
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return bundle.Printer(locale)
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
	fakeBins(t, map[string]string{
		"java": "echo 'openjdk 27.0.1.1'",
		"languagetool": `if [ "$1" = "--version" ]; then echo "LanguageTool version 6.8"; exit 0; fi
` + body,
	})
}

func fakeBins(t *testing.T, scripts map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	call := provider.Call{Path: "languagetool languages", Printer: testPrinter(t)}
	t.Setenv("PATH", t.TempDir())
	refuse(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
	fake(t, "exit 1")
	refuse(t, call, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
	call.Path = "languagetool check"
	call.Args = []string{filepath.Join(dir, "missing")}
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	refuse(t, call, usage)
	if err := os.WriteFile(call.Args[0], []byte("Test."), 0o600); err != nil {
		t.Fatal(err)
	}
	call.Flags = map[string]string{"language": "--http"}
	refuse(t, call, usage)
	call.Flags = map[string]string{"language": "zz"}
	fake(t, "echo \"java.lang.IllegalArgumentException: 'zz' is not a language code known to LanguageTool\" >&2; exit 1")
	refuse(t, call, usage)
}

func TestCancellation(t *testing.T) {
	for signal, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		t.Run(signal.String(), func(t *testing.T) {
			marker := filepath.Join(t.TempDir(), "started")
			fake(t, ": > '"+marker+"'\nexec /bin/sleep 10")
			call := provider.Call{Path: "languagetool languages", Printer: testPrinter(t)}
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: signal, Want: want, Paths: []string{t.TempDir()}}, func(ctx context.Context) contract.Outcome { return read(ctx, call) })
		})
	}
}

// Read-only commands do not have the dry-run mode required by Refuses.
func refuse(t *testing.T, call provider.Call, want contract.Verdict) {
	t.Helper()
	for _, call.JSON = range []bool{false, true} {
		out := read(t.Context(), call)
		answer := registry(t).Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
		if answer.Verdict != want || out.Effect != contract.NoEffect {
			t.Fatalf("got %+v, want %+v", answer, want)
		}
	}
}

func TestInputValidation(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	call := provider.Call{Printer: testPrinter(t)}
	if err := os.Mkdir("texts", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"bad\x00", "\xff"} {
		writeSample(t, "texts/bad", bad)
		for mode, path := range map[string]string{"check": "texts/bad", "tree": "texts"} {
			call.Path = "languagetool " + mode
			call.Args = []string{path}
			refuse(t, call, usage)
		}
	}
	call.Path = "languagetool bitext"
	call.Args = []string{"pair"}
	for _, bad := range []string{"", "a", "a\t", "a\tb\tc", "a\tb\nmissing"} {
		writeSample(t, "pair", bad)
		refuse(t, call, usage)
	}
	if err := syscall.Mkfifo("pipe", 0o600); err != nil {
		t.Fatal(err)
	}
	call.Path = "languagetool check"
	for _, path := range []string{"pipe", "missing/../pair"} {
		call.Args = []string{path}
		refuse(t, call, usage)
	}
	if os.Geteuid() != 0 {
		if err := os.Mkdir("locked", 0o000); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod("locked", 0o700) }()
		call.Path = "languagetool tree"
		call.Args = []string{"locked"}
		refuse(t, call, usage)
	}
}

func writeSample(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

const (
	ltTime    = "Time: 1ms for 1 sentences (1000.0 sentences/sec)"
	ltProfile = "Analyze time: 1 ms\nTesting 4 rules\nRule ID\nTotal rule time: 1 ms"
	ltTrace   = "<S> This[DT]\n5679 rules activated for language English (US)"
)

func TestCommands(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("texts/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("texts/child", "link"); err != nil {
		t.Fatal(err)
	}
	writeSample(t, "texts/note", "This is is red.\n\nThat is is blue.")
	writeSample(t, "texts/other", "a\tb\n")
	writeSample(t, "-note", "a\tb\n")
	for _, name := range []string{"JAVA_TOOL_OPTIONS", "JDK_JAVA_OPTIONS", "_JAVA_OPTIONS"} {
		t.Setenv(name, "bad")
	}
	t.Setenv("LC_ALL", "C")
	for _, tc := range []struct {
		mode, path, body, want string
		count                  int
	}{
		{"check", "-note", `echo '{"language":{"code":"en"},"matches":[]}'`, "Matches found", 0},
		{"languages", "", "echo 'en English'", "English", 1},
		{"detect", "-note", "echo 'Using English for file text' >&2; echo '" + ltTime + "'", "Detected language: English", 0},
		{"tags", "-note", "echo '<S> This[DT]'", "This[DT]", 1},
		{"unknown", "-note", "printf '%s\\nUnknown words: [abc]\\n' '" + ltTime + "'", "abc", 1},
		{"bitext", "-note", `case "$*" in *"-m de "*) echo '` + ltTime + `';; *) exit 1;; esac`, "Time:", 0},
		{"profile", "-note", "printf '%s\\n' '" + ltProfile + "'", "4 rules", 4},
		{"analyze", "-note", "echo '" + ltTime + "'; printf '%s\\n' '" + ltTrace + "' >&2", "5679 rules", 0},
		{"apply", "link/../note", `[ "$file" = link/../note ] && printf 'été'`, "été", 3},
		{"tree", "texts", "echo '" + ltTime + "'", "texts/other", 0},
		{"lines", "texts/note", `echo '1.) Line 2, column 6, Rule ID: REPEAT'`, "Line 3, column", 2},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			call := provider.Call{Path: "languagetool " + tc.mode, Printer: testPrinter(t), Flags: map[string]string{"mother": "de"}}
			if tc.path != "" {
				call.Args = []string{tc.path}
			}
			t.Setenv("PATH", t.TempDir())
			refuse(t, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman})
			fake(t, `[ -z "$JAVA_TOOL_OPTIONS$JDK_JAVA_OPTIONS$_JAVA_OPTIONS" ] || exit 1
case "$LC_ALL" in *.UTF-8) ;; *) exit 1;; esac
for file do :; done
[ "$file" != "-note" ] || exit 1
`+tc.body)
			for _, call.JSON = range []bool{false, true} {
				var buf bytes.Buffer
				call.Stdout = &buf
				out := read(t.Context(), call)
				data, ok := out.Data.(map[string]any)
				if !ok || data["count"] != tc.count || call.JSON && buf.Len() != 0 || !call.JSON && !strings.Contains(buf.String(), tc.want) {
					t.Fatalf("%+v %q", out, buf.String())
				}
				if tc.mode == "detect" && data["language"] != "English" {
					t.Fatal(data)
				}
			}
		})
	}
	fake(t, `echo '{"matches":'`)
	refuse(t, provider.Call{Path: "languagetool check", Printer: testPrinter(t), Args: []string{"-note"}}, contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime})
	if b, err := os.ReadFile("-note"); err != nil || string(b) != "a\tb\n" {
		t.Fatal("changed input")
	}
}

func TestDetectedLanguageHuman(t *testing.T) {
	path := filepath.Join(t.TempDir(), "note")
	writeSample(t, path, "A test.")
	fake(t, "echo 'Using English for file note' >&2; echo '"+ltTime+"'")
	var stdout bytes.Buffer
	printer := localizedPrinter(t, i18n.Pseudo.String())
	call := provider.Call{Path: "languagetool detect", Args: []string{path}, Printer: printer, Stdout: &stdout}
	out := read(t.Context(), call)
	want := printer.T("languagetool.detected", map[string]any{"Language": "English"})
	if len(out.Errors) != 0 || !strings.HasPrefix(stdout.String(), want+"\n") {
		t.Fatal(stdout.String(), out)
	}
}

func TestLauncherEnvironment(t *testing.T) {
	t.Setenv("JAVA_HOME", "/chosen/jdk")
	for _, key := range []string{"JAVA_TOOL_OPTIONS", "_JAVA_OPTIONS", "JDK_JAVA_OPTIONS", "CLASSPATH"} {
		t.Setenv(key, "unexpected")
	}
	fake(t, `[ "$JAVA_HOME" = /chosen/jdk ] && [ -z "$JAVA_TOOL_OPTIONS$_JAVA_OPTIONS$JDK_JAVA_OPTIONS$CLASSPATH" ] || exit 1
echo 'en English'`)
	call := provider.Call{Path: "languagetool languages", Printer: testPrinter(t)}
	out := read(t.Context(), call)
	if registry(t).Decide(out).Exit != contract.ExitOK || out.Data.(map[string]any)["count"] != 1 {
		t.Fatalf("launcher: %+v", out)
	}
}

func TestLanguageQuoting(t *testing.T) {
	call := provider.Call{Path: "languagetool check", Printer: testPrinter(t), Flags: map[string]string{"language": "!"}}
	out := read(t.Context(), call)
	if registry(t).Decide(out).Lead != contract.UsageInvalid || out.Errors[0].Message != `Unsupported language code "!".` {
		t.Fatalf("invalid code: %+v", out)
	}
}
