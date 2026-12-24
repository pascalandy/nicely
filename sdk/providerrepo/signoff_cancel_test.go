package providerrepo

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"syscall"
	"testing"
)

// TestSignoffCancellation composes isolated signoff with the real checker's signal handler.
func TestSignoffCancellation(t *testing.T) {
	source, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	bin := cancelCanonical(t, t.TempDir())
	cancelCommand(t, source, nil, "go", "build", "-o", filepath.Join(bin, "providerrepo"), "./sdk/providerrepo/cmd/providerrepo")
	cancelCommand(t, filepath.Join(source, "tools"), nil, "go", "build", "-o", filepath.Join(bin, "checker"), "./cmd/check")
	// Signoff starts about twenty fake tools before the fixture is ready. Under -race, this
	// test binary takes six times the CPU of an ordinary build to start, so the tools use one.
	cancelCommand(t, source, nil, "go", "test", "-race=false", "-c", "-o", filepath.Join(bin, "helper"), "./sdk/providerrepo")
	for _, name := range []string{"providerrepo", "checker", "helper"} {
		t.Logf("binary=%s sha256=%x", name, sha256.Sum256(cancelRead(t, filepath.Join(bin, name))))
	}
	for _, mode := range []string{"metadata", "execution", "stubborn"} {
		for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
			if mode == "stubborn" && sig == syscall.SIGINT {
				continue
			}
			t.Run(fmt.Sprintf("%s/%s", mode, sig), func(t *testing.T) { cancelCase(t, source, bin, mode, sig) })
		}
	}
}
