package veracrypt

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pascalandy/nicely/providers/veracrypt/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalsInBothModes(t *testing.T) {
	useFake(t, "")
	dir := inFolder(t)
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	for name, content := range map[string]string{
		"old.hc": "old", "empty": "", "two": "a\nb\n", "tab": "a\tb\n", "nul": "a\x00b\n", "latin": "caf\xe9\n",
		"long": strings.Repeat("a", 129) + "\n",
	} {
		write(t, name, content)
	}
	for _, folder := range []string{"folder", "closed"} {
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod("closed", 0o500); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("nowhere", "broken"); err != nil {
		t.Fatal(err)
	}
	apart := t.TempDir()
	locked, pipe := filepath.Join(apart, "locked"), filepath.Join(apart, "pipe")
	write(t, locked, "secret\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	const volume, keyfile = "volume create", "keyfile create"
	for _, tc := range []struct {
		name, path, arg string
		flags           flags
		code            contract.Code
	}{
		{"occupied volume", volume, "old.hc", volumeFlags(nil), client.CodeOutputExists},
		{"occupied by a folder", volume, "folder", volumeFlags(nil), client.CodeOutputExists},
		{"occupied by a link", keyfile, "broken", nil, client.CodeOutputExists},
		{"occupied keyfile", keyfile, "old.hc", nil, client.CodeOutputExists},
		{"volume over the password", volume, "pw", volumeFlags(nil), client.CodeOutputExists},
		{"device", keyfile, "/dev/null", nil, client.CodeOutputExists},
		{"missing folder", volume, "none/new.hc", volumeFlags(nil), contract.UsageInvalid},
		{"missing folder before ..", keyfile, "none/../new.key", nil, contract.UsageInvalid},
		{"file as a folder", keyfile, "old.hc/new.key", nil, contract.UsageInvalid},
		{"folder name", volume, "folder/", volumeFlags(nil), client.CodeOutputExists},
		{"no name", keyfile, "", nil, contract.UsageInvalid},
		{"name that is no UTF-8", keyfile, "new\xff.key", nil, contract.UsageInvalid},
		{"missing password file", volume, "new.hc", volumeFlags(flags{"password-file": "none"}), client.CodeFileNotFound},
		{"locked password file", volume, "new.hc", volumeFlags(flags{"password-file": locked}), client.CodePermissionDenied},
		{"folder as a password file", volume, "new.hc", volumeFlags(flags{"password-file": "folder"}), contract.UsageInvalid},
		{"pipe as a password file", volume, "new.hc", volumeFlags(flags{"password-file": pipe}), contract.UsageInvalid},
		{"empty password", volume, "new.hc", volumeFlags(flags{"password-file": "empty"}), client.CodeInvalidPassword},
		{"two lines", volume, "new.hc", volumeFlags(flags{"password-file": "two"}), client.CodeInvalidPassword},
		{"control character", volume, "new.hc", volumeFlags(flags{"password-file": "tab"}), client.CodeInvalidPassword},
		{"NUL byte", volume, "new.hc", volumeFlags(flags{"password-file": "nul"}), client.CodeInvalidPassword},
		{"password that is no UTF-8", volume, "new.hc", volumeFlags(flags{"password-file": "latin"}), client.CodeInvalidPassword},
		{"long password", volume, "new.hc", volumeFlags(flags{"password-file": "long"}), client.CodeInvalidPassword},
		{"no size", volume, "new.hc", flags{"password-file": "pw"}, contract.UsageInvalid},
		{"word as a size", volume, "new.hc", volumeFlags(flags{"size": "max"}), contract.UsageInvalid},
		{"negative size", volume, "new.hc", volumeFlags(flags{"size": "-1M"}), contract.UsageInvalid},
		{"unknown unit", volume, "new.hc", volumeFlags(flags{"size": "1MKB"}), contract.UsageInvalid},
		{"small size", volume, "new.hc", volumeFlags(flags{"size": "298496"}), contract.UsageInvalid},
		{"part of a sector", volume, "new.hc", volumeFlags(flags{"size": "299009"}), contract.UsageInvalid},
		{"size over 64 bits", volume, "new.hc", volumeFlags(flags{"size": "9000000000T"}), contract.UsageInvalid},
		{"size over the disk", volume, "new.hc", volumeFlags(flags{"size": "8000000T"}), client.CodeNoSpace},
		{"unknown encryption", volume, "new.hc", volumeFlags(flags{"encryption": "des"}), contract.UsageInvalid},
		{"unknown hash", volume, "new.hc", volumeFlags(flags{"hash": "sha-1"}), contract.UsageInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.path, tc.arg, tc.flags), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	// Only the run finds a folder without the right to write.
	refuses(t, volume, "closed/new.hc", volumeFlags(nil), client.CodePermissionDenied, contract.ExitUsage)
	refuses(t, keyfile, "closed/new.key", nil, client.CodePermissionDenied, contract.ExitUsage)
}

func TestPrerequisite(t *testing.T) {
	dir := inFolder(t)
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	check := func(t *testing.T) {
		providertest.Refuses(t, Provider, newCall(t, "volume create", "new.hc", volumeFlags(nil)), want, dir)
		providertest.Refuses(t, Provider, newCall(t, "keyfile create", "new.key", nil), want, dir)
		refuses(t, "test", "", nil, contract.PrereqMissing, contract.ExitHuman)
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		check(t)
	})
	for _, answer := range []string{"VeraCrypt 1.26.30", "VeraCrypt 1.9", "VeraCrypt 1", "TrueCrypt 7.1", ""} {
		t.Run("version "+answer, func(t *testing.T) {
			useFake(t, "version:"+answer)
			check(t)
		})
	}
	t.Run("no answer", func(t *testing.T) {
		client.VersionRun = 50 * time.Millisecond
		defer func() { client.VersionRun = 10 * time.Second }()
		useFake(t, "slow-version")
		check(t)
	})
	for _, answer := range []string{"VeraCrypt 1.26.31", "VeraCrypt 1.26.31.1", "VeraCrypt 1.27", "VeraCrypt 2.0"} {
		useFake(t, "version:"+answer)
		done(t, "test", "", nil)
	}
}

// TestFailures maps each message of VeraCrypt. No failure publishes a file or leaves a private folder.
func TestFailures(t *testing.T) {
	inFolder(t)
	for _, tc := range []struct {
		behavior string
		code     contract.Code
		exit     contract.ExitCode
	}{
		{"fail:Incorrect volume size", client.CodeNoSpace, contract.ExitUsage},
		{"fail:The password from standard input is not valid in the character encoding of the current locale (US-ASCII)", client.CodeInvalidPassword, contract.ExitUsage},
		{"fail:The entered password is too long: its UTF-8 representation exceeds 128 bytes.", client.CodeInvalidPassword, contract.ExitUsage},
		{"fail:VeraCrypt::TestFailed at VeraCrypt::EncryptionTest::TestXts:1", client.CodeSelfTestFailed, contract.ExitRuntime},
		{"fail:Something new", contract.Runtime, contract.ExitRuntime},
		{"fail:cannot open Incorrect volume size", contract.Runtime, contract.ExitRuntime},
		{"short", contract.Runtime, contract.ExitRuntime},
		{"long", contract.Runtime, contract.ExitRuntime},
		{"hole", contract.Runtime, contract.ExitRuntime},
		{"nothing", contract.Runtime, contract.ExitRuntime},
	} {
		t.Run(tc.behavior, func(t *testing.T) {
			useFake(t, tc.behavior)
			refuses(t, "volume create", "new.hc", volumeFlags(nil), tc.code, tc.exit)
			if !strings.Contains(tc.behavior, "password") {
				refuses(t, "keyfile create", "new.key", nil, tc.code, tc.exit)
			}
			for _, name := range []string{"new.hc", "new.key"} {
				if _, err := os.Lstat(name); err == nil {
					t.Errorf("%s exists", name)
				}
			}
		})
	}
	useFake(t, "fail:VeraCrypt::TestFailed at VeraCrypt::EncryptionTest::TestXts:1")
	refuses(t, "test", "", nil, client.CodeSelfTestFailed, contract.ExitRuntime)
	for _, behavior := range []string{"fail:odd", "test:", "test:Some self-tests passed"} {
		useFake(t, behavior)
		refuses(t, "test", "", nil, contract.Runtime, contract.ExitRuntime)
	}
}

func TestLateWriterIsKept(t *testing.T) {
	inFolder(t)
	useFake(t, "late:new.hc")
	refuses(t, "volume create", "new.hc", volumeFlags(nil), client.CodeOutputExists, contract.ExitUsage)
	refuses(t, "keyfile create", "new.hc", nil, client.CodeOutputExists, contract.ExitUsage)
	if data, err := os.ReadFile("new.hc"); err != nil || string(data) != "LATE" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestCancels(t *testing.T) {
	dir := inFolder(t)
	started := filepath.Join(t.TempDir(), "started")
	useFake(t, "hang:"+started)
	for _, tc := range []struct {
		signal syscall.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		for _, call := range []provider.Call{
			newCall(t, "volume create", "new.hc", volumeFlags(nil)), newCall(t, "keyfile create", "new.key", nil), newCall(t, "test", "", nil),
		} {
			_ = os.Remove(started)
			providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: started, Signal: tc.signal, Want: tc.want, Paths: []string{dir}},
				func(ctx context.Context) contract.Outcome { return Provider.Handlers[call.Path](ctx, call) })
		}
	}
}
