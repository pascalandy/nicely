package providertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// CompetingWriter checks a single file publication against a write during processing.
// Setup installs the fake with the supplied shell fragment and returns a fresh call for the output path.
func CompetingWriter(t *testing.T, p provider.Provider, command, name string, setup func(t *testing.T, output, action string) provider.Call) {
	t.Helper()
	LinkedOutput(t, p, command, name, func(t *testing.T, dir string) provider.Call { return setup(t, dir+"/"+name, ":\n") })
	for _, kind := range []string{"control", "create", "force-create", "edit"} {
		t.Run(command+"/"+kind, func(t *testing.T) {
			if err := checkWriter(t, p, command, name, setup, kind); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func checkWriter(t *testing.T, p provider.Provider, command, name string, setup func(*testing.T, string, string) provider.Call, kind string) error {
	m, err := contract.ParseManifest(p.Manifest, "")
	if err != nil {
		return err
	}
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return fmt.Errorf("expected a base filename, got %q", name)
	}
	dir := t.TempDir()
	output := filepath.Join(dir, name)
	marker := filepath.Join(t.TempDir(), "done")
	if kind == "edit" || kind == "control" {
		if err := os.WriteFile(output, []byte("old\n"), 0o600); err != nil {
			return err
		}
	}
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
	// Run once, even when the command calls the same fake again to verify the result.
	action := ":"
	if kind != "control" {
		action = "printf 'new\\n' > " + quote(output)
		if kind == "edit" {
			waitForFileClock(t, output)
			action = fmt.Sprintf("/usr/bin/touch -r %[1]s %[2]s && %[3]s && /usr/bin/touch -r %[2]s %[1]s", quote(output), quote(marker), action)
		}
	}
	script := "if [ ! -f " + quote(marker) + " ]; then " + action + " && echo done > " + quote(marker) + " || exit 1; fi\n"
	c := setup(t, output, script)
	if c.Path != command || p.Handlers[command] == nil {
		return fmt.Errorf("expected handler call for %q, got %q", command, c.Path)
	}
	c = machineCall(m, c, false)
	delete(c.Flags, "force")
	if kind != "create" {
		c.Flags["force"] = "true"
	}
	v, err := refusalVerdict(m.Registry(), p.Handlers[command](t.Context(), c))
	if err != nil {
		return err
	}
	if b, err := os.ReadFile(marker); err != nil {
		return fmt.Errorf("fake did not complete the action, verdict %+v: %w", v, err)
	} else if string(b) != "done\n" {
		return fmt.Errorf("incomplete action marker, verdict %+v", v)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if len(entries) != 1 || entries[0].Name() != name || !entries[0].Type().IsRegular() {
		return fmt.Errorf("expected only %s, got %v", name, entries)
	}
	b, err := os.ReadFile(output)
	if err != nil {
		return err
	}
	if kind == "control" {
		if v.Exit != 0 || string(b) == "old\n" {
			return fmt.Errorf("undisturbed replacement failed: %+v", v)
		}
	} else if v.Exit == 0 || string(b) != "new\n" {
		return fmt.Errorf("expected refusal preserving the other writer's file, got %+v, bytes preserved=%t", v, string(b) == "new\n")
	}
	return nil
}

// Some kernels timestamp all writes in one tick identically. Start the edit on a later tick.
func waitForFileClock(t *testing.T, path string) {
	t.Helper()
	old, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(t.TempDir(), "probe")
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if err := os.WriteFile(probe, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		now, err := os.Stat(probe)
		if err != nil {
			t.Fatal(err)
		}
		if now.ModTime().After(old.ModTime()) {
			return
		}
	}
	t.Fatal("file system clock did not advance")
}
