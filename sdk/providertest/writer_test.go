package providertest

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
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

// Exercise the public suite so dropping first-child cases cannot leave its tests green.
func TestCompetingWriterPhases(t *testing.T) {
	manifest := refusalManifest + `
requires={bins=["writer-tool"]}
[programs.writer-tool]
version="1.0.0"
`
	observed := map[string]string{}
	handler := func(ctx context.Context, c provider.Call) contract.Outcome {
		if c.Flags["dry-run"] == "true" {
			return contract.Outcome{}
		}
		for _, phase := range []string{"probe", "work"} {
			if err := exec.CommandContext(ctx, "writer-tool", phase).Run(); err != nil {
				t.Fatal(err)
			}
			if data, _ := os.ReadFile(c.Args[0]); string(data) == "new\n" {
				observed[c.Args[1]] = phase
				return contract.Outcome{Errors: []contract.Problem{{Code: "DEMO_INVALID"}}}
			}
		}
		if err := os.WriteFile(c.Args[0], []byte("result"), 0o600); err != nil {
			t.Fatal(err)
		}
		return contract.Outcome{}
	}
	p := provider.Provider{Manifest: []byte(manifest), Handlers: map[string]provider.Handler{"demo run": handler}}
	CompetingWriter(t, p, "demo run", "out", func(t *testing.T, output, action string) provider.Call {
		bin := t.TempDir()
		body := "#!/bin/sh\nif [ \"$1\" = work ];then\n" + action + "fi\n"
		if err := os.WriteFile(bin+"/writer-tool", []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin)
		return provider.Call{Path: "demo run", Args: []string{output, filepath.Base(t.Name())}}
	})
	want := map[string]string{"first-create": "probe", "first-force-create": "probe", "first-edit": "probe", "create": "work", "force-create": "work", "edit": "work"}
	if !maps.Equal(observed, want) {
		t.Errorf("action timing %v, want %v", observed, want)
	}
}
