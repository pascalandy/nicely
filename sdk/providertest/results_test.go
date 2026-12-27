package providertest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// A deliberately wrong handler reverses every verdict. The child must report every variant separately.
func TestRequiresAll(t *testing.T) {
	wrong := os.Getenv("NCLY_TEST_RESULTS") == "wrong"
	handler := func(_ context.Context, c provider.Call) contract.Outcome {
		if (len(c.Args) == 3) != wrong {
			return contract.Outcome{}
		}
		return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
	}
	p := provider.Provider{Manifest: []byte(refusalManifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	wantResults := map[string][]string{
		"control":   {"first", "middle", "last"},
		"without-1": {"middle", "last"},
		"without-2": {"first", "last"},
		"without-3": {"first", "middle"},
		"empty":     nil,
	}
	setup := func(t *testing.T, got []string) FileCase {
		key := filepath.Base(t.Name())
		if want, ok := wantResults[key]; !ok || !slices.Equal(got, want) {
			t.Errorf("%s got %v, want %v", key, got, want)
		}
		delete(wantResults, key)
		return FileCase{Call: provider.Call{Path: "demo run", Args: got}, Protected: []string{t.TempDir()}}
	}
	RequiresAll(t, p, "demo run", []string{"first", "middle", "last"}, setup)
	if len(wantResults) != 0 {
		t.Errorf("missing results: %v", wantResults)
	}
	if wrong {
		t.Run("short", func(t *testing.T) { RequiresAll(t, p, "demo run", []string{"one"}, setup) })
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRequiresAll$")
	cmd.Env = append(os.Environ(), "NCLY_TEST_RESULTS=wrong")
	output, err := cmd.CombinedOutput()
	for _, want := range []string{"demo_run/control", "demo_run/without-1", "demo_run/without-2", "demo_run/without-3", "demo_run/empty", "supply at least two required results"} {
		if err == nil || !strings.Contains(string(output), want) {
			t.Errorf("missing %s: %v %s", want, err, output)
		}
	}
}
