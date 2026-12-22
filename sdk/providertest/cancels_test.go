package providertest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const cancelManifest = `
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
requires = { bins = ["sleeper"] }

[commands.result.schema]
type = "object"

[programs.sleeper]
version = "1.0"
probe = ["--version"]
`

func TestCancelsPortableSignals(t *testing.T) {
	cases := []struct {
		name     string
		signal   os.Signal
		wantCode contract.Code
		wantExit contract.ExitCode
	}{
		{"sigint", syscall.SIGINT, contract.Interrupted, contract.ExitInterrupted},
		{"sigterm", syscall.SIGTERM, contract.Terminated, contract.ExitTerminated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work := t.TempDir()
			in := filepath.Join(work, "keep.txt")
			if err := os.WriteFile(in, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(t.TempDir(), "started")
			bin := t.TempDir()
			script := "#!/bin/sh\nset -eu\n" +
				`if [ "${1:-}" = "--version" ]; then echo "sleeper 1.0"; exit 0; fi` + "\n" +
				`printf '1\n' > "` + marker + "\"\nexec /bin/sleep 10\n"
			if err := os.WriteFile(filepath.Join(bin, "sleeper"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)

			out := Cancels(t, contract.Core, CancelCase{
				Marker: marker,
				Signal: tc.signal,
				Want:   contract.Verdict{Lead: tc.wantCode, Exit: tc.wantExit},
				Paths:  []string{work},
			}, func(ctx context.Context) contract.Outcome {
				return wrap.Run(ctx, provider.Call{Path: "demo run"}, wrap.Program{
					Name:     "sleeper",
					Input:    in,
					Manifest: []byte(cancelManifest),
				}, func(e wrap.Ended) contract.Outcome {
					return e.Failed()
				})
			})
			if len(out.Errors) != 1 || !strings.Contains(out.Errors[0].Message, in) {
				t.Fatalf("unexpected errors: %+v", out.Errors)
			}
		})
	}
}
