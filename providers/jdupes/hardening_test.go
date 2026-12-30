package jdupes

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/command"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/spf13/cobra"
)

func executeManifestCLI(t *testing.T, args ...string) error {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	p := bundle.Printer("en")
	root := &cobra.Command{Use: "ncly", SilenceErrors: true, SilenceUsage: true}
	command.AddGlobalFlags(root, p)
	command.AddManifest(root, p, p, m, func(contract.Command) func(*cobra.Command, []string) error {
		return func(*cobra.Command, []string) error { return nil }
	})
	root.SetArgs(append([]string{"jdupes"}, args...))
	return root.Execute()
}

func TestMinSizeBoundsUsageInvalid(t *testing.T) {
	cmds := []string{"find", "summary", "report", "check", "unique", "dedupe", "hardlink", "split"}
	for _, verb := range cmds {
		var messages []string
		for _, tc := range []struct {
			value string
			want  string
		}{
			{"0", "at least 1"},
			{"-1", "at least 1"},
			{"fast", "Expected type integer"},
		} {
			err := executeManifestCLI(t, verb, "probe", "--min-size", tc.value)
			var fail *command.Failure
			if !errors.As(err, &fail) || len(fail.Outcome.Errors) != 1 {
				t.Fatalf("%s --min-size=%s: got %v", verb, tc.value, err)
			}
			got := fail.Outcome.Errors[0]
			if got.Code != contract.UsageInvalid || !strings.Contains(got.Message, tc.want) {
				t.Fatalf("%s --min-size=%s: got %+v, want %q", verb, tc.value, got, tc.want)
			}
			messages = append(messages, got.Message)
		}
		if messages[0] == messages[2] || messages[1] == messages[2] {
			t.Fatalf("%s: expected distinct range vs type diagnostics, got %v", verb, messages)
		}
		if err := executeManifestCLI(t, verb, "probe", "--min-size", "1"); err != nil {
			t.Fatalf("%s --min-size=1 failed: %v", verb, err)
		}
	}
}

func TestExtensionValidation(t *testing.T) {
	fixture(t)
	fake(t, "exit 1")
	invalid := []string{"", ",", "txt,", ",txt", "txt,,pdf", ".txt", " txt", "txt, pdf", "txt pdf", "txt\tpdf", "txt\npdf"}
	for _, ext := range invalid {
		call := invocation(t, "find", "tree")
		call.Flags["extension"] = ext
		out := handle(t.Context(), call)
		if got := registry(t).Decide(out); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
			t.Fatalf("extension=%q: got %+v", ext, got)
		}
	}
	fake(t, `case "$*" in *"-X onlyext:txt,pdf"*) echo 'No duplicates found.' ;; *"-X onlyext:txt"*) echo 'No duplicates found.' ;; *) exit 1 ;; esac`)
	for _, ext := range []string{"txt", "txt,pdf"} {
		call := invocation(t, "find", "tree")
		call.Flags["extension"] = ext
		if out := handle(t.Context(), call); len(out.Errors) != 0 {
			t.Fatalf("extension=%q: unexpected errors %+v", ext, out.Errors)
		}
	}
}

func TestStdoutSilentOnRefusalAndFailure(t *testing.T) {
	fixture(t)
	for _, jsonMode := range []bool{false, true} {
		// Confirmation refusals on change commands must write nothing to stdout.
		fake(t, matches)
		for _, verb := range []string{"dedupe", "hardlink", "split"} {
			call := invocation(t, verb, "tree")
			call.JSON = jsonMode
			var stdout bytes.Buffer
			call.Stdout = &stdout
			out := handle(t.Context(), call)
			if got := registry(t).Decide(out); got.Lead != contract.ConfirmationRequired || got.Exit != contract.ExitUsage {
				t.Fatalf("%s json=%t: got %+v", verb, jsonMode, got)
			}
			if stdout.Len() != 0 {
				t.Fatalf("%s json=%t: leaked stdout %q", verb, jsonMode, stdout.String())
			}
		}

		// Apply failure under --force must write nothing to stdout.
		fake(t, `if [ "$2" = "-B" ]; then exit 1; else `+matches+`; fi`)
		call := invocation(t, "dedupe", "tree")
		call.Flags["force"] = "true"
		call.JSON = jsonMode
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if got := registry(t).Decide(out); got.Lead != contract.Runtime || got.Exit != 1 {
			t.Fatalf("dedupe apply fail json=%t: got %+v", jsonMode, got)
		}
		if stdout.Len() != 0 {
			t.Fatalf("dedupe apply fail json=%t: leaked stdout %q", jsonMode, stdout.String())
		}

		// Missing folder refusal must write nothing to stdout.
		call = invocation(t, "find", "absent")
		call.JSON = jsonMode
		stdout.Reset()
		call.Stdout = &stdout
		out = handle(t.Context(), call)
		if got := registry(t).Decide(out); got.Lead != contract.UsageInvalid || got.Exit != contract.ExitUsage {
			t.Fatalf("find missing json=%t: got %+v", jsonMode, got)
		}
		if stdout.Len() != 0 {
			t.Fatalf("find missing json=%t: leaked stdout %q", jsonMode, stdout.String())
		}
	}
}

func TestSplitRefusesZeroAndPositiveDuplicates(t *testing.T) {
	fixture(t)
	a0, b0 := stat(t, "tree/a"), stat(t, "tree/b")
	want := contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage}

	// Zero hard-link duplicates still require --force and keep files untouched.
	fake(t, "echo 'No duplicates found.'")
	call := invocation(t, "split", "tree")
	var stdout bytes.Buffer
	call.Stdout = &stdout
	if out := handle(t.Context(), call); registry(t).Decide(out) != want || stdout.Len() != 0 {
		t.Fatalf("split zero duplicates: %+v stdout=%q", out, stdout.String())
	}
	if !os.SameFile(a0, stat(t, "tree/a")) || !os.SameFile(b0, stat(t, "tree/b")) {
		t.Fatal("split zero duplicates touched files")
	}

	// Interactive mode shows effect fact and refuses when declined.
	call.Mode = contract.Interactive
	call.Stdin = strings.NewReader("n\n")
	stdout.Reset()
	out := handle(t.Context(), call)
	if got := registry(t).Decide(out); got != want {
		t.Fatalf("split interactive decline: %+v", got)
	}
	if !strings.Contains(stdout.String(), "Effect") || !strings.Contains(stdout.String(), "Changes: 0") {
		t.Fatalf("split interactive prompt missing effect fact: %q", stdout.String())
	}

	// Positive hard-link duplicates also refuse without --force and stay linked.
	if err := os.Remove("tree/b"); err != nil {
		t.Fatal(err)
	}
	if err := os.Link("tree/a", "tree/b"); err != nil {
		t.Fatal(err)
	}
	fake(t, matches)
	call = invocation(t, "split", "tree")
	stdout.Reset()
	call.Stdout = &stdout
	if out := handle(t.Context(), call); registry(t).Decide(out) != want || stdout.Len() != 0 {
		t.Fatalf("split positive duplicates: %+v stdout=%q", out, stdout.String())
	}
	if !os.SameFile(stat(t, "tree/a"), stat(t, "tree/b")) {
		t.Fatal("split unlinked files without --force")
	}
}

func TestPlainTextStdoutReadsDryRunsAndWrites(t *testing.T) {
	fixture(t)
	file(t, "tree/u", "only")
	file(t, "tree/empty", "")
	if err := os.Symlink("a", "tree/sym"); err != nil {
		t.Fatal(err)
	}
	fake(t, `case "$2" in
	-u) printf 'tree/u\0\n' ;;
	-B) printf '  [SRC] tree/a\n  ====> tree/b\n\n' ;;
	*) printf 'tree/a\0tree/b\0\n' ;;
	esac`)
	for _, verb := range []string{"find", "summary", "report", "check", "unique"} {
		call := invocation(t, verb, "tree")
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if len(out.Errors) != 0 || strings.TrimSpace(stdout.String()) == "" {
			t.Fatalf("%s plain stdout failed: errs=%+v out=%q", verb, out.Errors, stdout.String())
		}
	}
	for _, verb := range []string{"dedupe", "hardlink", "split"} {
		call := invocation(t, verb, "tree")
		call.Flags["dry-run"] = "true"
		var stdout bytes.Buffer
		call.Stdout = &stdout
		out := handle(t.Context(), call)
		if len(out.Errors) != 0 || strings.TrimSpace(stdout.String()) == "" {
			t.Fatalf("%s dry-run plain stdout failed: errs=%+v out=%q", verb, out.Errors, stdout.String())
		}
	}
	call := invocation(t, "dedupe", "tree")
	call.Flags["force"] = "true"
	var stdout bytes.Buffer
	call.Stdout = &stdout
	out := handle(t.Context(), call)
	if len(out.Errors) != 0 || !strings.Contains(stdout.String(), "Completed changes: 1") {
		t.Fatalf("dedupe write plain stdout failed: errs=%+v out=%q", out.Errors, stdout.String())
	}
}

func TestBase64PrefixEncoding(t *testing.T) {
	fixture(t)
	if err := os.Mkdir("base64:dir", 0o700); err != nil {
		t.Fatal(err)
	}
	file(t, "base64:dir/a", "same")
	file(t, "base64:dir/b", "same")
	fake(t, `printf 'base64:dir/a\0base64:dir/b\0\n'`)
	groups := success(t, invocation(t, "find", "base64:dir"))["groups"].([][]string)
	if len(groups) != 1 || groups[0][0] != "base64:YmFzZTY0OmRpci9h" || groups[0][1] != "base64:YmFzZTY0OmRpci9i" {
		t.Fatalf("unexpected encoded groups: %v", groups)
	}
}
