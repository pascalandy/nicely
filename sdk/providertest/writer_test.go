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
