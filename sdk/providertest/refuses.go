package providertest

import (
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/internal/programs"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Refuses checks a handler's dry run and run against the same refusal and protected paths.
// Give a validated call without dry-run and use fake dependencies. Both calls use JSON mode and empty stdin.
// Use the refuses scenario command for process exits, host checks and coverage.
func Refuses(t *testing.T, p provider.Provider, call provider.Call, want contract.Verdict, paths ...string) {
	t.Helper()
	if err := checkRefusal(t.Context(), p, call, want, paths); err != nil {
		t.Fatalf("%s: %v", call.Path, err)
	}
}

func checkRefusal(ctx context.Context, p provider.Provider, call provider.Call, want contract.Verdict, paths []string) error {
	manifest, err := contract.ParseManifest(p.Manifest, "")
	if err != nil {
		return err
	}
	cmd, ok := manifest.Command(call.Path)
	handler := p.Handlers[call.Path]
	if !ok || !manifest.Runs(cmd) || !cmd.Modes.DryRun || handler == nil {
		return fmt.Errorf("expected a runnable command with a dry run and a handler")
	}
	if _, given := call.Flags["dry-run"]; given {
		return fmt.Errorf("omit the dry-run flag")
	}
	registry := manifest.Registry()
	if exit, found := registry.Exit(want.Lead); !found || exit != want.Exit || exit == contract.ExitOK {
		return fmt.Errorf("invalid refusal %s with exit %d", want.Lead, want.Exit)
	}
	coverage := Coverage{manifest: manifest}
	for _, d := range manifest.DeclaredCodes {
		if d.Code == want.Lead {
			scope := coverage.codeScope(d)
			for _, mode := range []string{"dry_run", "run"} {
				if !slices.Contains(scope, codeObservation{call.Path, mode, "error", want.Lead}) {
					return fmt.Errorf("%s is outside the declared scope for %s", want.Lead, mode)
				}
			}
		}
	}
	before, err := snapshotFiles(paths, false)
	if err != nil {
		return err
	}
	for _, mode := range []string{"dry_run", "run"} {
		c := machineCall(manifest, call, mode == "dry_run")
		out := handler(ctx, c)
		got, err := refusalVerdict(registry, out)
		if err != nil {
			return fmt.Errorf("%s: %w", mode, err)
		}
		if got != want {
			return fmt.Errorf("%s returned %q exit %d, want %q exit %d", mode, got.Lead, got.Exit, want.Lead, want.Exit)
		}
		if out.Effect != contract.NoEffect {
			return fmt.Errorf("%s reported an effect (%d)", mode, out.Effect)
		}
		after, err := snapshotFiles(paths, false)
		if err != nil {
			return err
		}
		if !maps.Equal(before, after) {
			return fmt.Errorf("%s changed protected paths %v", mode, paths)
		}
	}
	return nil
}

// Finish panics on unregistered problems. Report that failure on this case
// without catching panics from the handler itself.
func refusalVerdict(r contract.Registry, out contract.Outcome) (v contract.Verdict, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = fmt.Errorf("invalid outcome: %v", failure)
		}
	}()
	answer := r.Finish(out, func(code contract.Code) contract.Problem { return contract.Problem{Code: code} })
	return answer.Verdict, nil
}

func machineCall(manifest contract.Manifest, call provider.Call, dry bool) provider.Call {
	c := call
	programs.Bind(&c, manifest, c.Path)
	c.Args = slices.Clone(call.Args)
	c.Flags = map[string]string{}
	maps.Copy(c.Flags, call.Flags)
	// A reused preparation fixture may set the flag. Execution must still run.
	delete(c.Flags, "dry-run")
	if dry {
		c.Flags["dry-run"] = "true"
	}
	c.Lists = make(map[string][]string, len(call.Lists))
	for key, values := range call.Lists {
		c.Lists[key] = slices.Clone(values)
	}
	c.JSON, c.Mode = true, contract.NonInteractive
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(""), io.Discard, io.Discard
	return c
}
