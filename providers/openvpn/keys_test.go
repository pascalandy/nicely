package openvpn

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/openvpn/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestWindowsLines proves that a server key with the line ends of Windows works, as openvpn itself takes it.
func TestWindowsLines(t *testing.T) {
	server := pattern(128)
	key := write(t, strings.ReplaceAll(pemKey(serverName, server), "\n", "\r\n"))
	fake(t, "2.7.10", gives(t, pemKey(clientName, wrapKey(t, server, stamp))))
	if out := run(t, "client-key generate", []string{key, filepath.Join(t.TempDir(), "new.key")}, nil); len(out.Errors) != 0 {
		t.Fatalf("%+v", out)
	}
}

// TestKeyLayout proves that a server key in a layout that openvpn does not read is refused before the run.
func TestKeyLayout(t *testing.T) {
	fake(t, "2.7.10", "exit 9")
	dir, valid := t.TempDir(), pemKey(serverName, pattern(128))
	for name, text := range map[string]string{
		"blank line first": afterLine(valid, 1, "\n"), "blank line inside": afterLine(valid, 2, "\n"), "shorter lines": valid[:80] + "\n" + valid[80:],
	} {
		call := provider.Call{Path: "openvpn " + clientPath, Args: []string{write(t, text), filepath.Join(dir, "new.key")}, Printer: testPrinter(t)}
		t.Run(name, func(t *testing.T) {
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodeInvalidServerKey, Exit: contract.ExitUsage}, dir)
		})
	}
}

// afterLine puts a text after the line n of a file.
func afterLine(file string, n int, text string) string {
	parts := strings.SplitAfterN(file, "\n", n+1)
	return strings.Join(parts[:n], "") + text + parts[n]
}
