package providertest

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// PrivateOutput verifies a new file or tree under a private umask.
func PrivateOutput(t *testing.T, p provider.Provider, command string, c provider.Call, path string) {
	t.Helper()
	if err := checkPrivate(t, p, command, c, path); err != nil {
		t.Fatalf("%s: %v", command, err)
	}
}

func checkPrivate(t *testing.T, p provider.Provider, command string, c provider.Call, path string) error {
	m, err := contract.ParseManifest(p.Manifest, "")
	if err != nil {
		return err
	}
	if c.Path != command || p.Handlers[command] == nil {
		return fmt.Errorf("expected handler call for %q", command)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return fmt.Errorf("expected absent output %s", path)
	}
	// Chdir rejects a parallel test or parent before changing process-wide state.
	t.Chdir(".")
	defer syscall.Umask(syscall.Umask(0o077))
	c = machineCall(m, c, false)
	v, err := refusalVerdict(m.Registry(), p.Handlers[command](t.Context(), c))
	if err != nil {
		return err
	}
	if v.Exit != 0 {
		return fmt.Errorf("expected success, got %+v", v)
	}
	return filepath.WalkDir(path, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 {
			return fmt.Errorf("expected private file or directory at %s, got %v", name, info.Mode())
		}
		return nil
	})
}
