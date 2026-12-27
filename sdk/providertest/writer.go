package providertest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// WriterCodes gives the expected refusal for a competing create and for either forced case.
type WriterCodes struct{ Create, Force contract.Code }

// CompetingWriter checks a single file publication against a write during processing.
// Only suites supplying WriterCodes also exercise the first child, including version probes.
// Setup installs the fake with the supplied shell fragment and returns a fresh call for the output path.
func CompetingWriter(t *testing.T, p provider.Provider, command, name string, setup func(t *testing.T, output, action string) provider.Call, codes ...WriterCodes) {
	t.Helper()
	LinkedOutput(t, p, command, name, func(t *testing.T, dir string) provider.Call { return setup(t, dir+"/"+name, ":\n") })
	kinds := []string{"control", "create", "force-create", "edit"}
	if len(codes) > 0 {
		kinds = append(kinds, "first-create", "first-force-create", "first-edit")
	} else {
		t.Log("first child is not covered without WriterCodes")
	}
	for _, kind := range kinds {
		t.Run(command+"/"+kind, func(t *testing.T) {
			if err := checkWriter(t, p, command, name, setup, kind, codes...); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func checkWriter(t *testing.T, p provider.Provider, command, name string, setup func(*testing.T, string, string) provider.Call, kind string, codes ...WriterCodes) error {
	m, err := contract.ParseManifest(p.Manifest, "")
	if err != nil {
		return err
	}
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return fmt.Errorf("expected a base filename, got %q", name)
	}
	kind, first := strings.CutPrefix(kind, "first-")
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
	actionForTool := script
	if first {
		actionForTool = ":\n"
	}
	c := setup(t, output, actionForTool)
	if first {
		// Wrap every declared tool so the first one to run performs the disturbance.
		bin := t.TempDir()
		cmd, _ := m.Command(command)
		for _, name := range cmd.Requires.Bins {
			path, err := exec.LookPath(name)
			if err != nil {
				continue
			}
			wrapper := "#!/bin/sh\n" + script + "exec " + quote(path) + " \"$@\"\n"
			if err := os.WriteFile(filepath.Join(bin, name), []byte(wrapper), 0o700); err != nil {
				return err
			}
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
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
	if len(codes) > 0 && kind != "control" {
		want := codes[0].Force
		if kind == "create" {
			want = codes[0].Create
		}
		if v.Lead != want {
			return fmt.Errorf("writer conflict: got %s, want %s", v.Lead, want)
		}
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
