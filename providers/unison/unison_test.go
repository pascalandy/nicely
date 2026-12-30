package unison

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func setup(t *testing.T) provider.Call {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{
		Path:    "unison sync",
		Args:    []string{t.TempDir(), t.TempDir()},
		Flags:   map[string]string{},
		JSON:    true,
		Printer: bundle.Printer("en"),
	}
}

func fake(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nif [ \"$1\" = -version ]; then echo 'unison version 2.54.0'; exit 0; fi\n" + body
	if err := os.WriteFile(filepath.Join(bin, "unison"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
}

func dispatch(ctx context.Context, call provider.Call) contract.Outcome {
	return Provider.Handlers[call.Path](ctx, call)
}

func mustVerdict(t *testing.T, out contract.Outcome, wantCode contract.Code, wantExit int) {
	t.Helper()
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	v := m.Registry().Decide(out)
	if len(out.Errors) != 1 || out.Errors[0].Code != wantCode || v.Lead != wantCode || int(v.Exit) != wantExit {
		t.Fatalf("got errors=%+v verdict=%+v, want code=%s exit=%d", out.Errors, v, wantCode, wantExit)
	}
}

func TestContractAndPrereq(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
	c := setup(t)
	t.Setenv("PATH", "")
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}
	for _, tc := range []struct {
		path string
		args []string
	}{
		{"unison sync", c.Args},
		{"unison prefer", append(append([]string{}, c.Args...), "left")},
		{"unison path", append(append([]string{}, c.Args...), "x")},
	} {
		call := c
		call.Path = tc.path
		call.Args = tc.args
		providertest.Refuses(t, Provider, call, want, c.Args...)
	}
}

func TestOutcomesAndStderrInterpretation(t *testing.T) {
	c := setup(t)
	c.Flags["force"] = "true"

	for _, tc := range []struct {
		name   string
		script string
		want   []string
	}{
		{"empty-exit0", "exit 0", []string{}},
		{
			"normal-exit0",
			"printf '[BGN] Copying x\\n[END] Copying x\\nSynchronization complete at 10:00:00  (1 item transferred, 0 skipped, 0 failed)\\n' >&2; exit 0",
			[]string{},
		},
		{
			"marker-in-filename-exit0",
			"printf '[BGN] Copying Error: notes.txt from /a to /b\\n[END] Copying Error: notes.txt from /a to /b\\n' >&2; exit 0",
			[]string{},
		},
		{
			"skipped-exit1",
			"printf 'Synchronization complete at 10:00:00  (0 items transferred, 2 skipped, 0 failed)\\n  skipped: a (conflict)\\n  skipped: b (conflict)\\n' >&2; exit 1",
			[]string{"a (conflict)", "b (conflict)"},
		},
		{
			"mixed-transfer-and-skip-exit1",
			"printf '[CONFLICT] Skipping conflict\\n  contents changed on both sides\\n[BGN] Copying copyme from /a to /b\\n[END] Copying copyme\\nSynchronization complete at 10:00:00  (1 item transferred, 1 skipped, 0 failed)\\n  skipped: conflict (contents changed on both sides)\\n' >&2; exit 1",
			[]string{"conflict (contents changed on both sides)"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			out := dispatch(t.Context(), c)
			if len(out.Errors) != 0 {
				t.Fatalf("unexpected error: %+v", out.Errors)
			}
			data := out.Data.(map[string]any)
			if data["skipped"] != len(tc.want) || !reflect.DeepEqual(data["items"], tc.want) {
				t.Fatalf("got %+v, want %+v", data, tc.want)
			}
		})
	}

	overflowLine := "  skipped: " + strings.Repeat("a", 200) + " (contents changed on both sides)\\n"
	overflowScript := "s='" + overflowLine + "'; i=0; while [ $i -lt 13 ]; do s=\"$s$s\"; i=$((i+1)); done; " +
		"printf 'Synchronization complete at 10:00:00  (0 items transferred, 8192 skipped, 0 failed)\\n' >&2; " +
		"printf \"$s\" >&2; exit 1"

	for _, tc := range []struct {
		name     string
		script   string
		wantCode contract.Code
		wantExit int
	}{
		{"exit0-skipped", "printf '  skipped: x (conflict)\\n' >&2; exit 0", contract.Runtime, 1},
		{"exit0-failed", "printf '  failed: x\\n' >&2; exit 0", contract.Runtime, 1},
		{"exit0-error", "printf 'Error: Profile default not found\\n' >&2; exit 0", contract.Runtime, 1},
		{"exit0-incomplete", "printf 'Synchronization incomplete at 10:00:00\\n' >&2; exit 0", contract.Runtime, 1},
		{"exit1-no-summary", "printf '  skipped: x (conflict)\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-empty", "exit 1", contract.Runtime, 1},
		{"exit1-zero-skipped", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 0 skipped, 0 failed)\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-summary-failed", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 1 failed)\\n  skipped: x\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-dup-summary", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: x\\nSynchronization complete at 10:00:01  (0 items transferred, 1 skipped, 0 failed)\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-count-mismatch", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 4000 skipped, 0 failed)\\n  skipped: a (conflict)\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-output-limit", overflowScript, contract.Runtime, 1},
		{"exit1-fabricated-skip", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: one\\n  skipped: two (contents changed on both sides)\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-stray-line", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: one\\ntwo (contents changed on both sides)\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-blank-skipped", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: \\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-failed", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: x\\n  failed: y\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-error", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: x\\nError: Profile default not found\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit1-incomplete", "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: x\\nSynchronization incomplete\\n' >&2; exit 1", contract.Runtime, 1},
		{"exit2-incomplete", "printf 'Synchronization incomplete\\n  failed: x\\n' >&2; exit 2", "UNISON_INCOMPLETE", 1},
		{"exit3-error", "printf 'Error: Profile default not found\\n' >&2; exit 3", contract.Runtime, 1},
		{"exit42-unknown", "exit 42", contract.Runtime, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			mustVerdict(t, dispatch(t.Context(), c), tc.wantCode, tc.wantExit)
		})
	}
}

func TestStdoutModes(t *testing.T) {
	c := setup(t)
	c.Flags["force"] = "true"
	fake(t, "printf 'Synchronization complete at 10:00:00  (0 items transferred, 1 skipped, 0 failed)\\n  skipped: note (conflict)\\n' >&2; exit 1")

	for _, dry := range []string{"true", "false"} {
		t.Run("json-dry-"+dry, func(t *testing.T) {
			var buf bytes.Buffer
			call := c
			call.Flags = map[string]string{"force": "true", "dry-run": dry}
			call.JSON = true
			call.Stdout = &buf
			if out := dispatch(t.Context(), call); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			if buf.Len() != 0 {
				t.Fatalf("expected 0 stdout bytes in JSON mode, got %q", buf.String())
			}
		})
		t.Run("human-dry-"+dry, func(t *testing.T) {
			var buf bytes.Buffer
			call := c
			call.Flags = map[string]string{"force": "true", "dry-run": dry}
			call.JSON = false
			call.Stdout = &buf
			if out := dispatch(t.Context(), call); len(out.Errors) != 0 {
				t.Fatal(out)
			}
			if buf.Len() == 0 || bytes.HasPrefix(bytes.TrimSpace(buf.Bytes()), []byte("{")) {
				t.Fatalf("expected localized non-JSON text, got %q", buf.String())
			}
			if dry == "false" && !bytes.Contains(buf.Bytes(), []byte(`Skipped "note (conflict)"`)) {
				t.Fatalf("expected skipped item line, got %q", buf.String())
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestConfirmation(t *testing.T) {
	c := setup(t)
	fake(t, "exit 0")

	t.Run("non-interactive", func(t *testing.T) {
		mustVerdict(t, dispatch(t.Context(), c), contract.ConfirmationRequired, 2)
	})
	t.Run("interactive-yes", func(t *testing.T) {
		var out bytes.Buffer
		call := c
		call.Mode = contract.Interactive
		call.Stdin = bytes.NewBufferString("y\n")
		call.Stdout = &out
		if res := dispatch(t.Context(), call); len(res.Errors) != 0 {
			t.Fatal(res)
		}
	})
	t.Run("interactive-no", func(t *testing.T) {
		var out bytes.Buffer
		call := c
		call.Mode = contract.Interactive
		call.Stdin = bytes.NewBufferString("n\n")
		call.Stdout = &out
		mustVerdict(t, dispatch(t.Context(), call), contract.ConfirmationRequired, 2)
	})
	t.Run("interactive-error", func(t *testing.T) {
		var out bytes.Buffer
		call := c
		call.Mode = contract.Interactive
		call.Stdin = failingReader{}
		call.Stdout = &out
		mustVerdict(t, dispatch(t.Context(), call), contract.Runtime, 1)
	})
}
