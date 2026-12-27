package providertest

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// LinkedOutput checks where the command creates name. Append the operand to the folder without cleaning it.
func LinkedOutput(t *testing.T, p provider.Provider, command, name string, setup func(t *testing.T, folder string) provider.Call) {
	t.Helper()
	for _, kind := range []string{"plain", "linked"} {
		t.Run(command+"/"+kind, func(t *testing.T) {
			if err := checkLinked(t, p, command, name, setup, kind == "linked"); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func checkLinked(t *testing.T, p provider.Provider, command, name string, setup func(*testing.T, string) provider.Call, linked bool) error {
	m, err := contract.ParseManifest(p.Manifest, "")
	if err != nil {
		return err
	}
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return fmt.Errorf("expected a base filename, got %q", name)
	}
	real, other := t.TempDir(), t.TempDir()
	folder := real
	if linked {
		if err := os.Mkdir(real+"/sub", 0o700); err != nil {
			return err
		}
		if err := os.Symlink(real+"/sub", other+"/link"); err != nil {
			return err
		}
		if err := os.WriteFile(other+"/"+name, []byte("keep"), 0o600); err != nil {
			return err
		}
		if err := os.Chmod(other, 0o500); err != nil {
			return err
		}
		t.Cleanup(func() {
			if err := os.Chmod(other, 0o700); err != nil {
				t.Error(err)
			}
		})
		folder = other + "/link/.."
	}
	c := setup(t, folder)
	if c.Path != command || p.Handlers[command] == nil {
		return fmt.Errorf("expected handler call for %q", command)
	}
	if _, err := os.Lstat(real + "/" + name); !os.IsNotExist(err) {
		return fmt.Errorf("expected absent output %s", name)
	}
	for _, dry := range []bool{true, false} {
		paths := []string{other}
		if dry {
			paths = append(paths, real)
		}
		before, err := snapshotFiles(paths, false)
		if err != nil {
			return err
		}
		call := machineCall(m, c, dry)
		out := p.Handlers[command](t.Context(), call)
		if dry && out.Effect != contract.NoEffect {
			return fmt.Errorf("dry run reported an effect")
		}
		v, err := refusalVerdict(m.Registry(), out)
		if err != nil {
			return err
		}
		if v.Exit != 0 {
			return fmt.Errorf("dry=%t: expected success, got %+v", dry, v)
		}
		after, err := snapshotFiles(paths, false)
		if err != nil {
			return err
		}
		if !maps.Equal(before, after) {
			return fmt.Errorf("dry=%t: changed protected folders", dry)
		}
	}
	info, err := os.Lstat(real + "/" + name)
	if err != nil {
		return fmt.Errorf("inspect output in physical parent: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("no regular file %s in physical parent", name)
	}
	return nil
}
