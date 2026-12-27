package providertest

import (
	"context"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestWrongDiagnostic(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		handler := func(context.Context, provider.Call) contract.Outcome {
			code := contract.Code("DEMO_INVALID")
			if wrong {
				code = contract.UsageInvalid
			}
			return contract.Outcome{Errors: []contract.Problem{{Code: code}}}
		}
		p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
		c := FileCase{Call: provider.Call{Path: "demo run"}, Protected: []string{t.TempDir()}}
		err := checkFile(t, p, "demo run", c, false, contract.Verdict{Lead: "DEMO_INVALID", Exit: 2})
		if (err != nil) != wrong {
			t.Fatalf("wrong=%t: %v", wrong, err)
		}
	}
}

func TestDiagnosticRefusesEffects(t *testing.T) {
	handler := func(context.Context, provider.Call) contract.Outcome {
		return contract.Outcome{Effect: contract.RepeatableEffect, Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
	}
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	c := FileCase{Call: provider.Call{Path: "demo run"}, Protected: []string{t.TempDir()}}
	err := checkFile(t, p, "demo run", c, false, contract.Verdict{Lead: "DEMO_INVALID", Exit: 2})
	if err == nil || err.Error() != "refusal reported an effect" {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestDiagnosticVariants(t *testing.T) {
	const message = "invalid header"
	seen := map[string]int{}
	handler := func(_ context.Context, c provider.Call) contract.Outcome {
		text := c.Args[0]
		seen[text]++
		code := contract.Runtime
		if strings.HasSuffix(text, message) {
			code = "DEMO_INVALID"
		}
		return contract.Outcome{Errors: []contract.Problem{{Code: code}}}
	}
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	Diagnostic(t, p, "demo run", ToolError{Message: message, Want: contract.Verdict{Lead: "DEMO_INVALID", Exit: 2}}, func(t *testing.T, text string) FileCase {
		return FileCase{Call: provider.Call{Path: "demo run", Args: []string{text}}, Protected: []string{t.TempDir()}}
	})
	if seen[message] != 1 || seen["unrecognized tool message"] != 1 || seen["unrecognized tool message\n"+message] != 1 {
		t.Fatalf("diagnostics tested: %v", seen)
	}
}
