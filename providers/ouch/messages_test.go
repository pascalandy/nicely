package ouch

import (
	"testing"

	"github.com/pascalandy/nicely/providers/ouch/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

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
