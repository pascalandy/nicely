package providertest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

func TestDamagedFileDetectsMutation(t *testing.T) {
	for _, change := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "keep")
		if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		handler := func(context.Context, provider.Call) contract.Outcome {
			if change {
				if err := os.WriteFile(path, []byte("new"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
		}
		p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
		c := FileCase{Call: provider.Call{Path: "demo run"}, Protected: []string{path}}
		err := checkDamage(t, p, "demo run", c, false)
		if change && (err == nil || !strings.Contains(err.Error(), "refusal changed protected paths")) || !change && err != nil {
			t.Fatalf("change=%t: %v", change, err)
		}
	}
}

func TestDamagedFileAllowsWhatTheFormatPermits(t *testing.T) {
	handler := func(context.Context, provider.Call) contract.Outcome { return contract.Outcome{} }
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	DamagedFile(t, p, "demo run", []byte("whole"), func(t *testing.T, _ []byte) FileCase {
		const reason = "the command reads any bytes"
		return FileCase{Call: provider.Call{Path: "demo run"}, Protected: []string{t.TempDir()}, AllowEmpty: reason, AllowCuts: reason, AllowTrailing: reason}
	})
}

func TestDamagedFileExecutesDespiteDryRunFixture(t *testing.T) {
	handler := func(_ context.Context, c provider.Call) contract.Outcome {
		if c.Flags["dry-run"] == "true" {
			return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
		}
		return contract.Outcome{}
	}
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	flags := map[string]string{"dry-run": "true"}
	c := FileCase{Call: provider.Call{Path: "demo run", Flags: flags}, Protected: []string{t.TempDir()}}
	if err := checkDamage(t, p, "demo run", c, false); err == nil || !strings.Contains(err.Error(), "file acceptance") {
		t.Fatalf("expected the accepted damage, got %v", err)
	}
	if flags["dry-run"] != "true" {
		t.Fatal("the case changed the flags of its caller")
	}
}
