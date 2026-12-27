package providertest

import (
	"context"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestDirectPrograms(t *testing.T) {
	const manifest = `format_version=1
contract_version=1
domain="demo"
[programs.first]
version="1.2.3"
[programs.second]
version="4.5.6"
[[commands]]
path="demo"
summary="demo.summary"
[[commands]]
path="demo run"
summary="demo.run"
requires={bins=["first"]}
modes={dry_run=true}
[[commands]]
path="demo other"
summary="demo.other"
requires={bins=["second"]}
`
	handler := func(_ context.Context, c provider.Call) contract.Outcome {
		if req, ok := c.Requirement("first"); !ok || req.Version != "1.2.3" {
			t.Errorf("declared program missing: %v", req)
		}
		for _, name := range []string{"second", "undeclared"} {
			if _, ok := c.Requirement(name); ok {
				t.Errorf("unexpected program %s", name)
			}
		}
		return contract.Outcome{Errors: []contract.Problem{{Code: contract.UsageInvalid}}}
	}
	p := provider.Provider{Manifest: []byte(manifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	Refuses(t, p, provider.Call{Path: "demo run"}, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, t.TempDir())
}
