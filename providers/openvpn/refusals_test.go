package openvpn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/openvpn/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const clientPath = "client-key generate"

// TestRefusals proves that a dry run and a run refuse the same, before openvpn starts.
func TestRefusals(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	dir := t.TempDir()
	valid := pemKey(serverName, pattern(128))
	file := func(name, content string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	server, locked := file("server.key", valid, 0o600), write(t, valid)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	taken, output := file("taken.key", "keep\n", 0o600), filepath.Join(dir, "new.key")
	closed := filepath.Join(dir, "closed")
	if err := os.Mkdir(closed, 0o500); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink("nowhere", dangling); err != nil {
		t.Fatal(err)
	}
	type flags = map[string]string
	for _, tc := range []struct {
		name, path, server, output string
		flags                      flags
		want                       contract.Code
	}{
		{"missing server key", clientPath, dir + "/none.key", output, nil, client.CodeFileNotFound},
		{"missing parent", clientPath, dir + "/none/../server.key", output, nil, client.CodeFileNotFound},
		{"locked server key", clientPath, locked, output, nil, client.CodePermissionDenied},
		{"folder as server key", clientPath, dir, output, nil, contract.UsageInvalid},
		{"empty server key", clientPath, file("empty.key", "", 0o600), output, nil, client.CodeInvalidServerKey},
		{"shared key as server key", clientPath, file("shared.key", staticKey(256), 0o600), output, nil, client.CodeInvalidServerKey},
		{"token key as server key", clientPath, file("token.key", pemKey(tokenName, pattern(128)), 0o600), output, nil, client.CodeInvalidServerKey},
		{"short server key", clientPath, file("short.key", pemKey(serverName, pattern(64)), 0o600), output, nil, client.CodeInvalidServerKey},
		{"long server key", clientPath, file("long.key", pemKey(serverName, pattern(160)), 0o600), output, nil, client.CodeInvalidServerKey},
		{"cut server key", clientPath, file("cut.key", valid[:150], 0o600), output, nil, client.CodeInvalidServerKey},
		{"two server keys", clientPath, file("two.key", valid+valid, 0o600), output, nil, client.CodeInvalidServerKey},
		{"text before the server key", clientPath, file("text.key", "note\n"+valid, 0o600), output, nil, client.CodeInvalidServerKey},
		{"twice the first line", clientPath, file("head.key", valid[:strings.Index(valid, "\n")+1]+valid, 0o600), output, nil, client.CodeInvalidServerKey},
		{"broken block before the server key", clientPath, file("broken.key", "-----BEGIN broken\n"+valid, 0o600), output, nil, client.CodeInvalidServerKey},
		{"output under a file", "shared-key generate", "", server + "/new.key", nil, contract.UsageInvalid},
		{"large server key", clientPath, file("large.key", valid+strings.Repeat("\n", 64_000), 0o600), output, nil, client.CodeInvalidServerKey},
		{"empty metadata", clientPath, server, output, flags{"metadata": ""}, contract.UsageInvalid},
		{"long metadata", clientPath, server, output, flags{"metadata": strings.Repeat("a", 734)}, contract.UsageInvalid},
		{"server key as output", clientPath, server, server, nil, client.CodeOutputExists},
		{"taken client output", clientPath, server, taken, nil, client.CodeOutputExists},
		{"taken shared output", "shared-key generate", "", taken, nil, client.CodeOutputExists},
		{"taken server output", "server-key generate", "", taken, nil, client.CodeOutputExists},
		{"taken token output", "token-key generate", "", taken, nil, client.CodeOutputExists},
		{"folder as output", "shared-key generate", "", closed, nil, contract.UsageInvalid},
		{"link to nothing as output", "shared-key generate", "", dangling, nil, contract.UsageInvalid},
		{"output without a name", "shared-key generate", "", dir + "/", nil, contract.UsageInvalid},
		{"empty output", "token-key generate", "", "", nil, contract.UsageInvalid},
		{"output in no folder", "server-key generate", "", dir + "/none/new.key", nil, contract.UsageInvalid},
		{"output past a missing parent", "server-key generate", "", dir + "/none/../new.key", nil, contract.UsageInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "2.7.10", "echo started > '"+dir+"/started'; exit 9")
			args := []string{tc.output}
			if tc.path == clientPath {
				args = []string{tc.server, tc.output}
			}
			call := provider.Call{Path: "openvpn " + tc.path, Args: args, Flags: tc.flags, Printer: testPrinter(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.want, Exit: contract.ExitUsage}, dir)
		})
	}
	t.Run("closed folder", func(t *testing.T) {
		fake(t, "2.7.10", "exit 9")
		v := registry(t).Decide(run(t, "shared-key generate", []string{closed + "/new.key"}, nil))
		if v.Lead != client.CodePermissionDenied || v.Exit != contract.ExitUsage {
			t.Fatalf("got %+v", v)
		}
	})
}

// TestFailures proves that no output of a failed or lying openvpn reaches the folder of the user.
func TestFailures(t *testing.T) {
	server := pattern(128)
	other := append([]byte{9}, server[1:]...)
	wrapped := wrapKey(t, server, stamp)
	broken := append([]byte(nil), wrapped...)
	broken[0] ^= 1
	client1 := func(data []byte) string { return gives(t, pemKey(clientName, data)) }
	static := staticKey(256)
	laptop := map[string]string{"metadata": "laptop"}
	for _, tc := range []struct {
		name, path, body string
		flags            map[string]string
		want             contract.Code
		exit             contract.ExitCode
	}{
		{"unmatched failure", "shared-key generate", "echo 'ERROR: odd'; exit 1", nil, contract.Runtime, contract.ExitRuntime},
		{"server key that openvpn refuses", clientPath, "echo '2026-12-26 02:57:26 ERROR: invalid tls-crypt-v2 server key format'; exit 1", nil, client.CodeInvalidServerKey, contract.ExitUsage},
		{"known text on stderr", clientPath, "echo 'ERROR: invalid tls-crypt-v2 server key format' >&2; exit 1", nil, client.CodeInvalidServerKey, contract.ExitUsage},
		{"known text with another exit", clientPath, "echo 'ERROR: invalid tls-crypt-v2 server key format'; exit 2", nil, contract.Runtime, contract.ExitRuntime},
		{"no file", "server-key generate", ":", nil, contract.Runtime, contract.ExitRuntime},
		{"empty file", "server-key generate", ": > \"$key\"", nil, contract.Runtime, contract.ExitRuntime},
		{"cut shared key", "shared-key generate", gives(t, static[:300]), nil, contract.Runtime, contract.ExitRuntime},
		{"short shared key", "shared-key generate", gives(t, staticKey(240)), nil, contract.Runtime, contract.ExitRuntime},
		{"text after a shared key", "shared-key generate", gives(t, static+"x"), nil, contract.Runtime, contract.ExitRuntime},
		{"short server key", "server-key generate", gives(t, pemKey(serverName, pattern(127))), nil, contract.Runtime, contract.ExitRuntime},
		{"token key for a server key", "server-key generate", gives(t, pemKey(tokenName, server)), nil, contract.Runtime, contract.ExitRuntime},
		{"server key for a token key", "token-key generate", gives(t, pemKey(serverName, server)), nil, contract.Runtime, contract.ExitRuntime},
		{"broken block before a new key", "server-key generate", gives(t, "-----BEGIN broken\n"+pemKey(serverName, server)), nil, contract.Runtime, contract.ExitRuntime},
		{"short client key", clientPath, client1(wrapped[:300]), nil, contract.Runtime, contract.ExitRuntime},
		{"cut client key", clientPath, client1(wrapped[:len(wrapped)-1]), nil, contract.Runtime, contract.ExitRuntime},
		{"broken client key", clientPath, client1(broken), nil, contract.Runtime, contract.ExitRuntime},
		{"client key of another server", clientPath, client1(wrapKey(t, other, stamp)), nil, contract.Runtime, contract.ExitRuntime},
		{"lost metadata", clientPath, client1(wrapKey(t, server, "\x00")), laptop, contract.Runtime, contract.ExitRuntime},
		{"time for metadata", clientPath, client1(wrapped), laptop, contract.Runtime, contract.ExitRuntime},
		{"metadata for the time", clientPath, client1(wrapKey(t, server, "\x00laptop")), nil, contract.Runtime, contract.ExitRuntime},
		{"file of another program", "shared-key generate", "echo other > \"${key%/.ncly-*}/new.key\"; " + gives(t, static), nil, client.CodeOutputExists, contract.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			fake(t, "2.7.10", tc.body)
			args := []string{filepath.Join(dir, "new.key")}
			if tc.path == clientPath {
				args = append([]string{write(t, pemKey(serverName, server))}, args...)
			}
			if v := registry(t).Decide(run(t, tc.path, args, tc.flags)); v.Lead != tc.want || v.Exit != tc.exit {
				t.Fatalf("got %+v", v)
			}
			left, err := os.ReadDir(dir)
			if err != nil || tc.want != client.CodeOutputExists && len(left) != 0 {
				t.Fatalf("%v %v", left, err)
			}
			if tc.want == client.CodeOutputExists {
				if got, err := os.ReadFile(filepath.Join(dir, "new.key")); err != nil || string(got) != "other\n" || len(left) != 1 {
					t.Fatalf("%q %v %v", got, left, err)
				}
			}
		})
	}
}
