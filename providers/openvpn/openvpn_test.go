package openvpn

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const stamp = "\x01\x00\x00\x00\x00\x65\x00\x00\x00"

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestPrerequisite(t *testing.T) {
	server := write(t, pemKey(serverName, pattern(128)))
	check := func(t *testing.T) {
		for path := range Provider.Handlers {
			for _, json := range []bool{true, false} {
				for _, dry := range []string{"true", "false"} {
					args := []string{filepath.Join(t.TempDir(), "new.key")}
					if strings.Contains(path, "client-key") {
						args = append([]string{server}, args...)
					}
					out := Provider.Handlers[path](t.Context(), provider.Call{Path: path, Args: args, Flags: map[string]string{"dry-run": dry}, JSON: json, Printer: testPrinter(t)})
					if v := registry(t).Decide(out); v.Lead != contract.PrereqMissing || v.Exit != contract.ExitHuman {
						t.Fatalf("%s: got %+v", path, v)
					}
				}
			}
		}
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		check(t)
	})
	t.Run("older release", func(t *testing.T) {
		fake(t, "2.7.9", "exit 9")
		check(t)
	})
}

// TestKeys proves the call, the content, the mode, and the answer of each key, with a loose and a strict umask.
func TestKeys(t *testing.T) {
	server := pattern(128)
	long := strings.Repeat("é", 366) + "x"
	for _, tc := range []struct {
		name, path, content, want string
		flags                     map[string]string
		bits, metadata            int
	}{
		{"shared", "shared-key generate", staticKey(256), "--genkey secret STAGE", nil, 2048, 0},
		{"server", "server-key generate", pemKey(serverName, server), "--genkey tls-crypt-v2-server STAGE", nil, 1024, 0},
		{"token", "token-key generate", pemKey(tokenName, server), "--genkey auth-token STAGE", nil, 1024, 0},
		{"client", "client-key generate", pemKey(clientName, wrapKey(t, server, stamp)), "--tls-crypt-v2 SERVER --genkey tls-crypt-v2-client STAGE", nil, 2048, 0},
		{"client with metadata", "client-key generate", pemKey(clientName, wrapKey(t, server, "\x00my laptop")), "--tls-crypt-v2 SERVER --genkey tls-crypt-v2-client STAGE bXkgbGFwdG9w", map[string]string{"metadata": "my laptop"}, 2048, 9},
		{"client with the longest metadata", "client-key generate", pemKey(clientName, wrapKey(t, server, "\x00"+long)), "--tls-crypt-v2 SERVER --genkey tls-crypt-v2-client STAGE " + base64.StdEncoding.EncodeToString([]byte(long)), map[string]string{"metadata": long}, 2048, 733},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mask := range []int{0o022, 0o077, 0} {
				dir := t.TempDir()
				output, serverFile := filepath.Join(dir, "new key.key"), write(t, pemKey(serverName, server))
				args := []string{output}
				if strings.HasPrefix(tc.path, "client") {
					args = []string{serverFile, output}
				}
				seen := fake(t, "2.7.10", gives(t, tc.content))
				old := syscall.Umask(mask)
				out := run(t, tc.path, args, tc.flags)
				after := syscall.Umask(old)
				data, ok := out.Data.(fields)
				if !ok || data["output"] != output || data["key_bits"] != tc.bits || data["bytes_written"] != int64(len(tc.content)) {
					t.Fatalf("%+v", out)
				}
				if tc.metadata > 0 && data["metadata_bytes"] != tc.metadata || after != mask {
					t.Fatalf("%+v, umask %o", data, after)
				}
				got, err := os.ReadFile(output)
				if err != nil || string(got) != tc.content {
					t.Fatalf("content differs: %v", err)
				}
				info, err := os.Stat(output)
				if err != nil || info.Mode().Perm() != 0o600 {
					t.Fatalf("%v %v", info.Mode(), err)
				}
				if left, err := os.ReadDir(dir); err != nil || len(left) != 1 {
					t.Fatalf("%v %v", left, err)
				}
				call, err := os.ReadFile(seen)
				if err != nil {
					t.Fatal(err)
				}
				head, tail, _ := strings.Cut(strings.Replace(tc.want, "SERVER", serverFile, 1), "STAGE")
				line := strings.TrimSpace(string(call))
				if !strings.HasPrefix(line, head+dir+"/.ncly-") || !strings.HasSuffix(line, "/result.key"+tail) {
					t.Fatalf("got %q", line)
				}
			}
		})
	}
}

func TestDryRun(t *testing.T) {
	server := write(t, pemKey(serverName, pattern(128)))
	for _, path := range []string{"shared-key generate", "server-key generate", "token-key generate", "client-key generate"} {
		dir := t.TempDir()
		args := []string{filepath.Join(dir, "new.key")}
		if strings.HasPrefix(path, "client") {
			args = append([]string{server}, args...)
		}
		seen := fake(t, "2.7.10", "exit 9")
		data, ok := run(t, path, args, map[string]string{"dry-run": "true"}).Data.(fields)
		if !ok || data["dry_run"] != true || data["pending_checks"].([]provider.PendingCheck)[0].ID != "publication.link" {
			t.Fatalf("%s: %+v", path, data)
		}
		if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
			t.Fatalf("%s: %v %v", path, left, err)
		}
		if _, err := os.Stat(seen); err == nil {
			t.Fatalf("%s: a dry run started openvpn", path)
		}
	}
}

// TestPaths proves that each path keeps its meaning, also with a leading dash and with a link before "..".
func TestPaths(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("far/inner", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("far/inner", "link"); err != nil {
		t.Fatal(err)
	}
	server := pattern(128)
	for path, text := range map[string]string{"far/server.key": pemKey(serverName, server), "server.key": "\n", "--server.key": pemKey(serverName, server)} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ server, seen, output, saved string }{
		{"link/../server.key", "link/../server.key", "link/../new.key", "far/new.key"},
		{"--server.key", "./--server.key", "--new.key", "./--new.key"},
	} {
		for _, json := range []bool{true, false} {
			seen := fake(t, "2.7.10", gives(t, pemKey(clientName, wrapKey(t, server, stamp))))
			var stdout bytes.Buffer
			name := "openvpn client-key generate"
			out := Provider.Handlers[name](t.Context(), provider.Call{Path: name, Args: []string{tc.server, tc.output}, JSON: json, Stdout: &stdout, Printer: testPrinter(t)})
			if len(out.Errors) != 0 || !json && !strings.HasPrefix(stdout.String(), "Saved a new key of 2048 bits to ") {
				t.Fatalf("%s: %+v %q", tc.server, out, stdout.String())
			}
			if got, err := os.ReadFile(seen); err != nil || !strings.HasPrefix(string(got), "--tls-crypt-v2 "+tc.seen+" --genkey") {
				t.Fatalf("got %q %v", got, err)
			}
			if err := os.Remove(tc.saved); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestCancels(t *testing.T) {
	server := write(t, pemKey(serverName, pattern(128)))
	dir := t.TempDir()
	started := filepath.Join(t.TempDir(), "started")
	fake(t, "2.7.10", "echo part > \"$key\"; : > '"+started+"'; exec /bin/sleep 10")
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		_ = os.Remove(started)
		printer := testPrinter(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want, Paths: []string{server, dir}},
			func(ctx context.Context) contract.Outcome {
				path := "openvpn client-key generate"
				return Provider.Handlers[path](ctx, provider.Call{Path: path, Args: []string{server, filepath.Join(dir, "new.key")}, JSON: true, Printer: printer})
			})
	}
}
