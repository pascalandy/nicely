package ouch

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/ouch/client"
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
	dir := inFolder(t, map[string]string{
		"a.txt": "a", "d/a.txt": "other", "old.tar": "old", "empty": "", "in/x": "x", "in/old.tar": "x", "bad.tar": "text", "note.txt": "n",
		"pass": "secret", "two": "a\nb\n", "folder/a.txt/": "", "back\\slash": "x",
	})
	for link, target := range map[string]string{"broken": "nowhere", "to-folder": "d", "loop/self": ".", "leaves": "../x", "in-links/a": "../../x"} {
		if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("name\xff", []byte("x"), 0o600); err != nil {
		t.Skip("this file system refuses a name that is not UTF-8")
	}
	done(t, "compress good.tar a.txt", nil)
	for _, tc := range []struct {
		line  string
		flags map[string]string
		code  contract.Code
	}{
		{"compress out.tar nope", nil, client.CodeFileNotFound},
		{"decompress out nope.tar", nil, client.CodeFileNotFound},
		{"compress old.tar a.txt", nil, contract.ConfirmationRequired},
		{"compress a.txt a.txt", map[string]string{"format": "gz"}, contract.UsageInvalid},
		{"compress out a.txt", nil, client.CodeUnknownFormat},
		{"compress out.TAR a.txt", nil, client.CodeUnknownFormat},
		{"decompress out note.txt", nil, client.CodeUnknownFormat},
		{"compress out.rar a.txt", nil, contract.UsageInvalid},
		{"compress out.tar a.txt", map[string]string{"format": "tar.foo"}, contract.UsageInvalid},
		{"compress out.tar a.txt", map[string]string{"format": "gz.tar"}, contract.UsageInvalid},
		{"compress out.tar a.txt", map[string]string{"level": "3"}, contract.UsageInvalid},
		{"compress out.gz a.txt", map[string]string{"level": "10"}, contract.UsageInvalid},
		{"compress out.gz a.txt", map[string]string{"level": "3", "fast": "true"}, contract.UsageInvalid},
		{"compress out.gz a.txt note.txt", nil, contract.UsageInvalid},
		{"compress out.gz d", nil, contract.UsageInvalid},
		{"compress nope/out.tar a.txt", nil, contract.UsageInvalid},
		{"compress in/old.tar in", map[string]string{"force": "true"}, contract.UsageInvalid},
		{"compress out.tar a.txt d/a.txt", nil, client.CodeUnsupportedInput},
		{"compress out.tar " + pipe, nil, client.CodeUnsupportedInput},
		{"compress out.tar to-folder", nil, client.CodeUnsupportedInput},
		{"compress out.7z to-folder", nil, client.CodeUnsupportedInput},
		{"compress out.7z broken", nil, client.CodeUnsupportedInput},
		{"compress out.tar loop", map[string]string{"follow-symlinks": "true"}, client.CodeUnsupportedInput},
		{"compress out.zip name\xff", nil, client.CodeUnsupportedInput},
		{"compress out.sz empty", nil, client.CodeUnsupportedInput},
		{"compress out.tar leaves", nil, client.CodeUnsupportedInput},
		{"compress out.zip in-links", nil, client.CodeUnsupportedInput},
		{"compress out.zip back\\slash", nil, client.CodeUnsupportedInput},
		{"compress gone/../out.tar a.txt", nil, contract.UsageInvalid},
		{"decompress gone/../out good.tar", nil, contract.UsageInvalid},
		{"decompress out bad.tar", nil, client.CodeInvalidArchive},
		{"decompress out empty", map[string]string{"format": "gz"}, client.CodeInvalidArchive},
		{"decompress a.txt good.tar", nil, contract.UsageInvalid},
		{"decompress nope/out good.tar", nil, contract.UsageInvalid},
		{"decompress broken good.tar", nil, contract.UsageInvalid},
		{"decompress folder good.tar", nil, contract.UsageInvalid},
		{"decompress out good.tar good.tar", nil, contract.UsageInvalid},
		{"decompress . good.tar", nil, contract.ConfirmationRequired},
		{"decompress out good.tar", map[string]string{"password-file": "two"}, contract.UsageInvalid},
		{"decompress out good.tar", map[string]string{"password-file": "empty"}, contract.UsageInvalid},
		{"decompress out good.tar", map[string]string{"max-bytes": "0"}, contract.UsageInvalid},
	} {
		t.Run(tc.line, func(t *testing.T) {
			call := newCall(t, tc.line, tc.flags)
			if call.Flags == nil {
				call.Flags = map[string]string{}
			}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
		})
	}
	refuses(t, "list note.txt", nil, client.CodeUnknownFormat, contract.ExitUsage)
	refuses(t, "list a.gz", nil, client.CodeFileNotFound, contract.ExitUsage)
	refuses(t, "tree a.txt", map[string]string{"format": "gz"}, client.CodeNotListable, contract.ExitUsage)
}

// TestMessages maps each message of sources/ouch-experiments.txt and sources/ouch-review-runs.txt to its code, in both modes.
func TestMessages(t *testing.T) {
	for message, code := range map[string]contract.Code{
		"Failed to decompress a.tar\n - decompression output exceeded configured limit (see X)":    client.CodeTooLarge,
		"Unsupported zip archive\n - Password required to decrypt file":                            client.CodePasswordRequired,
		"7z error\n - PasswordRequired":                                                            client.CodePasswordRequired,
		"Invalid password\n - The provided password is incorrect":                                  client.CodePasswordRequired,
		"7z error\n - MaybeBadPassword(Custom { kind: Other, error: ChecksumVerificationFailed })": client.CodePasswordRequired,
		"failed to open file `a`: Permission denied (os error 13)":                                 client.CodePermissionDenied,
		"Invalid zip archive\n - Could not find EOCD":                                              client.CodeInvalidArchive,
		"7z error\n - Io(Error { kind: UnexpectedEof })":                                           client.CodeInvalidArchive,
		"Unexpected error in rar archive\n - File header damaged":                                  client.CodeInvalidArchive,
		"numeric field did not have utf-8 text: �z when getting cksum for n":                       client.CodeInvalidArchive,
		"archive header checksum mismatch":                                                         client.CodeInvalidArchive,
		"numeric field was not a number: xyz7433 when getting cksum for n":                         client.CodeInvalidArchive,
		"bzip3 error\n - Invalid file signature":                                                   client.CodeInvalidArchive,
		"Unexpected error in zip archive\n - compression method not supported: 64":                 client.CodeInvalidArchive,
		"unexpected EOF during skip":                                                               client.CodeInvalidArchive,
		"failed to read entire block":                                                              client.CodeInvalidArchive,
		"Failed to decompress a.tar\n - trying to unpack outside of destination path: /o":          client.CodeUnsafeArchive,
		"refusing to extract archive entry with unsafe path\n - entry: \"/etc/x\"":                 client.CodeUnsafeArchive,
		"refusing to create symlink escaping extraction root\n - link: \"l\"  target: \"../x\"":    client.CodeUnsafeArchive,
		// A name inside a message decides nothing.
		"Failed to decompress permission denied (os error 13)\n - archive header checksum mismatch":   client.CodeInvalidArchive,
		"Failed to decompress a.gz\n - failed to unpack `/o/password required\n - no: (os error 28)`": client.CodeInvalidArchive,
		"Failed to decompress exceeded configured limit.gz\n - unexpected end of file":                client.CodeInvalidArchive,
		"refusing to extract archive entry with unsafe path\n - entry: \"/x: Permission denied\"":     client.CodeUnsafeArchive,
	} {
		t.Run(message, func(t *testing.T) {
			useFake(t, "fail:"+message)
			dir := inFolder(t, map[string]string{"a.zip": "text"})
			call := newCall(t, "decompress out a.zip", map[string]string{})
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: code, Exit: contract.ExitUsage}, dir)
			if code == client.CodeUnsafeArchive {
				return
			}
			refuses(t, "list a.zip", nil, code, contract.ExitUsage)
			refuses(t, "tree a.zip", nil, code, contract.ExitUsage)
		})
	}
	useFake(t, "fail:Invalid password\n - The provided password is incorrect")
	dir := inFolder(t, map[string]string{"a.zip": "text", "pass": "no\n"})
	call := newCall(t, "decompress out a.zip", map[string]string{"password-file": "pass"})
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: client.CodePasswordRejected, Exit: contract.ExitUsage}, dir)
	useFake(t, "panic:")
	refuses(t, "decompress out a.zip", nil, client.CodeInvalidArchive, contract.ExitUsage)
	refuses(t, "list a.zip", nil, client.CodeInvalidArchive, contract.ExitUsage)
	write(t, map[string]string{"in.txt": "x"})
	// Without an archive of the caller, the same messages are a failure of the run, while ouch packs and in the check after it.
	for _, behavior := range []string{"panic:", "fail:bzip3 error", "fail:Unexpected error in zip archive", "fail:Password required to decrypt file", "fail-decompress:Invalid zip archive", "fail-list:7z error"} {
		useFake(t, behavior)
		refuses(t, "compress out.tar in.txt", nil, contract.Runtime, contract.ExitRuntime)
	}
	useFake(t, "fail:failed to open file `in.txt`: Permission denied (os error 13)")
	refuses(t, "compress out.tar in.txt", nil, client.CodePermissionDenied, contract.ExitUsage)
	for _, behavior := range []string{"fail:Something new", "silent:", "fail:Failed to decompress a.zip\n - No space left on device (os error 28)"} {
		useFake(t, behavior)
		refuses(t, "decompress out a.zip", nil, contract.Runtime, contract.ExitRuntime)
		refuses(t, "list a.zip", nil, contract.Runtime, contract.ExitRuntime)
	}
}

func TestMissingProgram(t *testing.T) {
	dir := inFolder(t, map[string]string{"a.txt": "a", "a.tar": "text"})
	t.Setenv("PATH", t.TempDir())
	want := contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}
	for _, line := range []string{"compress out.tar a.txt", "decompress out a.tar"} {
		providertest.Refuses(t, Provider, newCall(t, line, map[string]string{}), want, dir)
	}
	for _, line := range []string{"list a.tar", "tree a.tar"} {
		refuses(t, line, nil, contract.PrereqMissing, contract.ExitHuman)
	}
}
