package providertest

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

const refusalManifest = `format_version = 1
contract_version = 1
domain = "demo"

[[errors]]
code = "DEMO_INVALID"
exit = 2
commands = ["demo run"]

[[commands]]
path = "demo"
summary = "demo.summary"

[[commands]]
path = "demo run"
summary = "demo.run.summary"
modes = { dry_run = true }
`

func TestRefuses(t *testing.T) {
	var modes []string
	call := provider.Call{Path: "demo run", Args: []string{"file"}, Flags: map[string]string{"size": "1"}, Lists: map[string][]string{"lang": {"en"}}}
	handler := func(_ context.Context, c provider.Call) contract.Outcome {
		modes = append(modes, c.Flags["dry-run"])
		if !c.JSON || c.Mode != contract.NonInteractive || c.Args[0] != "file" || c.Flags["size"] != "1" || c.Lists["lang"][0] != "en" {
			t.Fatal("expected an independent machine call")
		}
		c.Args[0], c.Flags["size"], c.Lists["lang"][0] = "changed", "2", "de"
		return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
	}
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{call.Path: handler}}
	Refuses(t, p, call, contract.Verdict{Lead: "DEMO_INVALID", Exit: contract.ExitUsage}, t.TempDir())
	if !slices.Equal(modes, []string{"true", ""}) || call.Args[0] != "file" || call.Flags["size"] != "1" || call.Lists["lang"][0] != "en" {
		t.Fatalf("modes %q, call %+v", modes, call)
	}
}

func TestRefusalDetectsWrongVerdictOrMutation(t *testing.T) {
	for _, fault := range []string{"success", "wrong code", "wrong exit", "unknown", "no dry run", "wrong scope", "missing handler", "effect", "dry write", "run write"} {
		t.Run(fault, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "absent")
			want := contract.Verdict{Lead: "DEMO_INVALID", Exit: contract.ExitUsage}
			data := refusalManifest
			switch fault {
			case "wrong exit":
				want.Exit = contract.ExitRuntime
			case "unknown":
				want.Lead = "DEMO_UNDECLARED"
			case "no dry run":
				data = strings.Replace(data, "dry_run = true", "dry_run = false", 1)
			case "wrong scope":
				data = strings.Replace(data, "exit = 2", "exit = 2\nmodes = [\"run\"]", 1)
			}
			handler := func(_ context.Context, c provider.Call) contract.Outcome {
				dry := c.Flags["dry-run"] == "true"
				out := contract.Outcome{Errors: []contract.Problem{{Code: want.Lead}}}
				if fault == "success" && !dry {
					return contract.Outcome{}
				}
				if fault == "wrong code" && !dry {
					out.Errors[0].Code = contract.UsageInvalid
				}
				if fault == "effect" {
					out.Effect = contract.RepeatableEffect
				}
				if (fault == "dry write" && dry) || (fault == "run write" && !dry) {
					if err := os.WriteFile(path, nil, 0o600); err != nil {
						t.Fatal(err)
					}
				}
				return out
			}
			call := provider.Call{Path: "demo run"}
			p := provider.Provider{Manifest: []byte(data), Handlers: map[string]provider.Handler{call.Path: handler}}
			if fault == "missing handler" {
				p.Handlers = nil
			}
			if err := checkRefusal(t.Context(), p, call, want, []string{path}); err == nil {
				t.Fatalf("missed %s", fault)
			}
		})
	}
}
