package providertest

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestCompetingWriter(t *testing.T) {
	for _, overwrite := range []bool{true, false} {
		setup := func(t *testing.T, output, action string) provider.Call {
			return provider.Call{Path: "demo run", Args: []string{output, action}}
		}
		run := func(ctx context.Context, c provider.Call) contract.Outcome {
			if err := exec.CommandContext(ctx, "/bin/sh", "-c", c.Args[1]).Run(); err != nil {
				t.Fatal(err)
			}
			if overwrite {
				if err := os.WriteFile(c.Args[0], []byte("lost"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
		}
		p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": run}}
		err := checkWriter(t, p, "demo run", "out", setup, "edit")
		if overwrite && (err == nil || !strings.Contains(err.Error(), "other writer")) || !overwrite && err != nil {
			t.Fatalf("overwrite=%t: %v", overwrite, err)
		}
	}
}

// A comparison without the change time misses an edit that keeps the size and modification time.
// This handler makes that mistake, so the test fails when the edit stops keeping either one.
func TestCompetingWriterKeepsSizeAndTime(t *testing.T) {
	setup := func(t *testing.T, output, action string) provider.Call {
		return provider.Call{Path: "demo run", Args: []string{output, action}}
	}
	run := func(ctx context.Context, c provider.Call) contract.Outcome {
		before, err := os.Stat(c.Args[0])
		if err != nil {
			t.Fatal(err)
		}
		if err := exec.CommandContext(ctx, "/bin/sh", "-c", c.Args[1]).Run(); err != nil {
			t.Fatal(err)
		}
		after, err := os.Stat(c.Args[0])
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(before, after) || before.Mode() != after.Mode() || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
		}
		if err := os.WriteFile(c.Args[0], []byte("lost"), 0o600); err != nil {
			t.Fatal(err)
		}
		return contract.Outcome{}
	}
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": run}}
	if err := checkWriter(t, p, "demo run", "out", setup, "edit"); err == nil || !strings.Contains(err.Error(), "other writer") {
		t.Fatalf("expected the lost edit, got %v", err)
	}
}
