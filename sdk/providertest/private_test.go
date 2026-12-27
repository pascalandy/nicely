package providertest

import (
	"context"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestPrivateOutput(t *testing.T) {
	for _, leak := range []bool{false, true} {
		path := t.TempDir() + "/out"
		handler := func(context.Context, provider.Call) contract.Outcome {
			if err := os.WriteFile(path, []byte("ok"), 0o666); err != nil {
				t.Fatal(err)
			}
			if leak {
				if err := os.Chmod(path, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			return contract.Outcome{}
		}
		p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
		if err := checkPrivate(t, p, "demo run", provider.Call{Path: "demo run"}, path); (err != nil) != leak {
			t.Fatalf("leak=%t: %v", leak, err)
		}
	}
}
