package providertest

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestLinkedOutput(t *testing.T) {
	for _, clean := range []bool{true, false} {
		setup := func(_ *testing.T, folder string) provider.Call {
			return provider.Call{Path: "demo run", Args: []string{folder + "/out"}}
		}
		handler := func(_ context.Context, c provider.Call) contract.Outcome {
			path := c.Args[0]
			if clean {
				path = filepath.Clean(path)
			}
			if c.Flags["dry-run"] != "true" {
				if err := os.WriteFile(path, []byte("ok"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			return contract.Outcome{}
		}
		p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
		if err := checkLinked(t, p, "demo run", "out", setup, true); (err != nil) != clean {
			t.Fatalf("clean=%t: %v", clean, err)
		}
	}
}
