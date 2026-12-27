package providertest

import (
	"context"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestDamagedFile(t *testing.T) {
	for _, accept := range []bool{false, true} {
		handler := func(context.Context, provider.Call) contract.Outcome {
			if accept {
				return contract.Outcome{}
			}
			return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
		}
		p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
		c := FileCase{Call: provider.Call{Path: "demo run"}, Protected: []string{t.TempDir()}}
		if err := checkDamage(t, p, "demo run", c, false); (err != nil) != accept {
			t.Fatalf("accept=%t: %v", accept, err)
		}
	}
}
