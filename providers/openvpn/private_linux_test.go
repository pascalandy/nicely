package openvpn

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/pascalandy/nicely/providers/openvpn/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestOpenFolder gives a folder a default access list that lets each new file be read by all, whatever the umask is.
func TestOpenFolder(t *testing.T) {
	server := write(t, pemKey(serverName, pattern(128)))
	// Version 2, then the entries user::rwx, group::r-x, and other::r-x, each with no ID.
	list := []byte{2, 0, 0, 0, 1, 0, 7, 0, 255, 255, 255, 255, 4, 0, 5, 0, 255, 255, 255, 255, 32, 0, 5, 0, 255, 255, 255, 255}
	for _, tc := range []struct{ path, content string }{
		{"shared-key generate", staticKey(256)},
		{"server-key generate", pemKey(serverName, pattern(128))},
		{"token-key generate", pemKey(tokenName, pattern(128))},
		{clientPath, pemKey(clientName, wrapKey(t, pattern(128), stamp))},
	} {
		seen, dir := fake(t, "2.7.10", gives(t, tc.content)), t.TempDir()
		if err := unix.Setxattr(dir, "system.posix_acl_default", list, 0); err != nil {
			t.Fatal(err)
		}
		args := []string{filepath.Join(dir, "new.key")}
		if tc.path == clientPath {
			args = append([]string{server}, args...)
		}
		if v := registry(t).Decide(run(t, tc.path, args, nil)); v.Lead != client.CodeOutputNotPrivate || v.Exit != contract.ExitUsage {
			t.Errorf("%s: got %+v", tc.path, v)
		}
		if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
			t.Errorf("%s left %v, %v", tc.path, left, err)
		}
		if _, err := os.Stat(seen); err == nil {
			t.Errorf("%s started openvpn", tc.path)
		}
	}
}
