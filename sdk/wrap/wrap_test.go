package wrap

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
)

const testManifest = `
format_version = 1
contract_version = 1
domain = "demo"

[[commands]]
path = "demo"
summary = "demo.summary"

[[commands]]
path = "demo run"
summary = "demo.run.summary"
effects = {}
requires = { bins = ["tool"] }

[commands.result.schema]
type = "object"

[programs.tool]
version = "1.0"
probe = ["--version"]
`

func writeFakeTool(t *testing.T, body string) string {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "tool")
	script := "#!/bin/sh\nset -eu\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	return path
}

func TestCheckManifestFallbackAndMissing(t *testing.T) {
	t.Run("missing-program-with-nil-printer", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, out := Check(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Manifest: []byte(testManifest),
		})
		if out == nil {
			t.Fatal("expected PREREQ_MISSING outcome")
		}
		if got := contract.Core.Decide(*out); got != (contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}) {
			t.Fatalf("verdict = %#v, want PREREQ_MISSING/78", got)
		}
	})

	t.Run("found-with-version", func(t *testing.T) {
		wantPath := writeFakeTool(t, `if [ "${1:-}" = "--version" ]; then echo "tool 1.2.3"; exit 0; fi`)
		found, out := Check(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Manifest: []byte(testManifest),
		})
		if out != nil {
			t.Fatalf("unexpected outcome: %+v", out)
		}
		if found.Path != wantPath || found.Version != "1.2.3" {
			t.Fatalf("found = %+v, want path=%s version=1.2.3", found, wantPath)
		}
	})

	t.Run("too-old", func(t *testing.T) {
		writeFakeTool(t, `echo "tool 0.9"`)
		_, out := Check(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Manifest: []byte(testManifest),
		})
		if out == nil || contract.Core.Decide(*out).Lead != contract.PrereqMissing {
			t.Fatalf("got %+v, want PREREQ_MISSING", out)
		}
	})

	t.Run("undeclared", func(t *testing.T) {
		_, out := Check(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "other",
			Manifest: []byte(testManifest),
		})
		if out == nil || contract.Core.Decide(*out).Lead != contract.Runtime {
			t.Fatalf("got %+v, want RUNTIME", out)
		}
	})
}

func TestRunStdoutWriterBypassesOutputLimit(t *testing.T) {
	writeFakeTool(t, `if [ "${1:-}" = "--version" ]; then echo "tool 1.5"; exit 0; fi
printf '0123456789abcdef0123456789abcdef'
`)
	var streamed bytes.Buffer
	var decoded Ended
	out := Run(t.Context(), provider.Call{Path: "demo run"}, Program{
		Name:        "tool",
		Manifest:    []byte(testManifest),
		OutputLimit: 8,
		Stdout:      &streamed,
	}, func(e Ended) contract.Outcome {
		decoded = e
		return contract.Outcome{Data: map[string]any{"ok": true}}
	})
	if len(out.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", out.Errors)
	}
	if len(decoded.Stdout) != 0 {
		t.Fatalf("Ended.Stdout = %q, want empty when Program.Stdout is set", decoded.Stdout)
	}
	if got := streamed.String(); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("streamed = %q", got)
	}
}

func TestRunCaptureAndFailures(t *testing.T) {
	writeFakeTool(t, `if [ "${1:-}" = "--version" ]; then echo "tool 1.5"; exit 0; fi
case "${1:-}" in
  ok) printf 'hello'; exit 0 ;;
  fail) echo "bad input" >&2; exit 3 ;;
  big) printf '0123456789abcdef'; exit 0 ;;
  slow) exec /bin/sleep 5 ;;
esac`)

	t.Run("capture-ok", func(t *testing.T) {
		out := Run(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Args:     []string{"ok"},
			Manifest: []byte(testManifest),
		}, func(e Ended) contract.Outcome {
			if e.Exit != 0 || string(e.Stdout) != "hello" {
				return e.Malformed()
			}
			return contract.Outcome{Data: map[string]any{"msg": string(e.Stdout)}}
		})
		if len(out.Errors) != 0 || out.Data.(map[string]any)["msg"] != "hello" {
			t.Fatalf("unexpected outcome: %+v", out)
		}
	})

	t.Run("failed-and-malformed-include-input", func(t *testing.T) {
		out := Run(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Args:     []string{"fail"},
			Input:    "notes.txt",
			Manifest: []byte(testManifest),
		}, func(e Ended) contract.Outcome {
			return e.Failed()
		})
		if contract.Core.Decide(out).Lead != contract.Runtime || !strings.Contains(out.Errors[0].Message, "notes.txt") {
			t.Fatalf("unexpected failure outcome: %+v", out)
		}
	})

	t.Run("output-over-limit", func(t *testing.T) {
		out := Run(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:        "tool",
			Args:        []string{"big"},
			Input:       "big.bin",
			OutputLimit: 4,
			Manifest:    []byte(testManifest),
		}, func(e Ended) contract.Outcome {
			t.Fatal("decoder must not run on truncated stdout")
			return contract.Outcome{}
		})
		if contract.Core.Decide(out).Lead != contract.Runtime || !strings.Contains(out.Errors[0].Message, "big.bin") {
			t.Fatalf("unexpected outcome: %+v", out)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		out := Run(t.Context(), provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Args:     []string{"slow"},
			Input:    "slow.dat",
			Timeout:  150 * time.Millisecond,
			Manifest: []byte(testManifest),
		}, func(e Ended) contract.Outcome {
			t.Fatal("decoder must not run on timeout")
			return contract.Outcome{}
		})
		if contract.Core.Decide(out).Lead != contract.Runtime || !strings.Contains(out.Errors[0].Message, "slow.dat") {
			t.Fatalf("unexpected timeout outcome: %+v", out)
		}
	})

	t.Run("signal-precancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancelCause(t.Context())
		cancel(runner.SignalCause{Signal: syscall.SIGINT})
		out := Run(ctx, provider.Call{Path: "demo run"}, Program{
			Name:     "tool",
			Args:     []string{"ok"},
			Input:    "item.dat",
			Manifest: []byte(testManifest),
		}, func(e Ended) contract.Outcome {
			t.Fatal("decoder must not run when cancelled")
			return contract.Outcome{}
		})
		want := contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}
		if got := contract.Core.Decide(out); got != want {
			t.Fatalf("verdict = %#v, want %#v", got, want)
		}
		if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, "item.dat") {
			t.Fatalf("unexpected errors: %+v", out.Errors)
		}
	})
}
