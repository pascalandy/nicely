package wireguard

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/providers/wireguard/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestOpenFolder gives a folder a default access list that lets each new file be read by all, whatever the umask is.
func TestOpenFolder(t *testing.T) {
	fake(t, "1.0.20260223", good(t))
	dir := t.TempDir()
	// Version 2, then the entries user::rwx, group::r-x, and other::r-x, each with no ID.
	list := []byte{2, 0, 0, 0, 1, 0, 7, 0, 255, 255, 255, 255, 4, 0, 5, 0, 255, 255, 255, 255, 32, 0, 5, 0, 255, 255, 255, 255}
	if err := unix.Setxattr(dir, "system.posix_acl_default", list, 0); err != nil {
		t.Fatal(err)
	}
	want := contract.Verdict{Lead: client.CodeOutputNotPrivate, Exit: contract.ExitUsage}
	for _, verb := range []string{"genkey", "genpsk"} {
		failsClean(t, newCall(t, verb, filepath.Join(dir, "new")), want, dir)
	}
}
