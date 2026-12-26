package age

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/age/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const stop = `failed to wrap key for recipient #0: `

// messages holds one message of age 1.4.0 for each text of the catalog, as the runs in sources show them.
var messages = map[string]struct {
	line, message string
	code          contract.Code
	exit          contract.ExitCode
}{
	"identity_locked":         {keyed, `failed to obtain passphrase: could not read passphrase for "k": standard input is not a terminal`, client.CodeIdentityLocked, 2},
	"identity_public_key":     {keyed, `reading "k": failed to obtain public key for "k" SSH key: open k.pub: no such file or directory`, client.CodeInvalidIdentity, 2},
	"invalid_identity":        {keyed, `reading "k": failed to read "k": error at line 1: unknown identity type`, client.CodeInvalidIdentity, 2},
	"recipient_secret":        {listed, `failed to parse recipient file "k": "k": error at line 3: apparent identity found in recipients file`, client.CodeInvalidRecipient, 2},
	"invalid_recipients_file": {listed, `failed to parse recipient file "k": "k": no recipients found`, client.CodeInvalidRecipient, 2},
	"invalid_recipient":       {named, `unknown recipient type: "foo"`, client.CodeInvalidRecipient, 2},
	"mixed_recipients":        {named, `incompatible recipients: can't mix post-quantum and classic recipients, or the file`, client.CodeMixedRecipients, 2},
	"post_quantum_encrypt":    {named, `refusing to encrypt to recipients that are not post-quantum`, client.CodePostQuantumRequired, 78},
	"post_quantum_decrypt":    {opened, `refusing to decrypt a file that is not encrypted to post-quantum recipients`, client.CodePostQuantumRequired, 78},
	"no_match":                {opened, `no identity matched any of the recipients`, client.CodeNoMatch, 2},
	"passphrase_required":     {opened, `file is passphrase-encrypted but identities were specified with -i/--identity or -j`, client.CodePassphraseRequired, 2},
	"identity_required":       {unlocked, `batchpass plugin: file is not passphrase-encrypted`, client.CodeIdentityRequired, 2},
	"wrong_passphrase":        {unlocked, `batchpass plugin: incorrect passphrase`, client.CodeWrongPassphrase, 2},
	"work_factor_too_high":    {unlocked, `batchpass plugin: scrypt work factor too large: 23`, client.CodeWorkFactorTooHigh, 2},
	"plugin_missing":          {named, stop + `demo plugin: couldn't start plugin: "demo" plugin not found: exec: "age-plugin-demo"`, client.CodePluginMissing, 78},
	"plugin_failed":           {named, stop + `demo plugin: failed to read line: EOF`, client.CodePluginFailed, 1},
	"passphrase_stopped":      {locked, stop + `batchpass plugin: failed to read line: EOF`, contract.Runtime, 1},
	"runtime":                 {named, `write /dev/stdout: no space left on device`, contract.Runtime, 1},
	"invalid_file":            {opened, `bad header MAC`, client.CodeInvalidFile, 2},
}

const (
	named    = "encrypt in out --recipient foo"
	listed   = "encrypt in out --recipients-file k"
	keyed    = "encrypt in out --identity k"
	opened   = "decrypt in out --identity k"
	locked   = "passphrase encrypt in out --passphrase-file k"
	unlocked = "passphrase decrypt in out --passphrase-file k"
)

func TestMessagesOfAge(t *testing.T) {
	inFolder(t, map[string]string{"in": "a", "k": "key"})
	p := printer(t)
	for text, tc := range messages {
		useFake(t, "fail:"+tc.message)
		for _, mode := range []string{"", " --dry-run"} {
			refuses(t, tc.line+mode, tc.code, tc.exit)
			path := `"in"`
			if strings.Contains(tc.message, `"k":`) {
				path = `"k"`
			}
			if got, want := run(t, tc.line+mode).Errors[0].Message, p.T("age.error."+text, map[string]any{"Path": path}); got != want {
				t.Errorf("%s: %q, want %q", text, got, want)
			}
		}
	}
	for _, message := range []string{
		`failed to read header: parsing age header: file is empty`, `failed to read nonce: EOF`, `unexpected EOF`, `invalid armor: trailing data after armored file`,
		`failed to decrypt and authenticate payload chunk, file may be corrupted or tampered with`,
		`invalid mlkem768x25519 recipient block`, `invalid mlkem768x25519 recipient: invalid encapsulated key size`, `encrypted value has unexpected length`,
		`failed to parse X25519 recipient: illegal base64 data at input byte 38`, `invalid X25519 recipient block: incorrect file key size`,
	} {
		useFake(t, "fail:"+message)
		refuses(t, opened, client.CodeInvalidFile, 2)
	}
	for _, message := range []string{`batchpass plugin: invalid scrypt recipient block`, `batchpass plugin: scrypt work factor encoding invalid: "099"`, `batchpass plugin: failed to parse scrypt salt: x`} {
		useFake(t, "fail:"+message)
		refuses(t, unlocked, client.CodeInvalidFile, 2)
	}
	useFake(t, `fail:invalid AGE_PQC_REQUIRED value "maybe"`)
	refuses(t, named, contract.UsageInvalid, 2)
	// A value of the caller that looks like another message decides nothing.
	useFake(t, `fail:something new about "no identity matched any of the recipients"`)
	refuses(t, opened, contract.Runtime, 1)
	absent(t, "out")
}

func TestRefusalsInBothModes(t *testing.T) {
	useFake(t, "")
	dir := inFolder(t, map[string]string{
		"in": "a", "k": "key", "p": "pass", "old": "old", "folder/x": "", "none": "", "two": "a\nb\n", "nul": "a\x00b", "bad8": "\xff", "long": strings.Repeat("x", 4097), "text": "text",
	})
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		line string
		code contract.Code
	}{
		{"encrypt nope out --identity k", client.CodeFileNotFound},
		{"encrypt in out --identity nope", client.CodeFileNotFound},
		{"encrypt in out --recipients-file nope", client.CodeFileNotFound},
		{"decrypt in out --identity nope", client.CodeFileNotFound},
		{"passphrase encrypt in out --passphrase-file nope", client.CodeFileNotFound},
		{"encrypt in old --identity k", contract.ConfirmationRequired},
		{"passphrase encrypt in old --passphrase-file p", contract.ConfirmationRequired},
		{"encrypt in in --identity k --force", contract.UsageInvalid},
		{"encrypt in k --identity k --force", contract.UsageInvalid},
		{"passphrase encrypt in p --passphrase-file p --force", contract.UsageInvalid},
		{"encrypt in folder --identity k --force", contract.UsageInvalid},
		{"encrypt in nope/out --identity k", contract.UsageInvalid},
		{"encrypt in nope/../out --identity k", contract.UsageInvalid},
		{"encrypt folder out --identity k", contract.UsageInvalid},
		{"encrypt " + pipe + " out --identity k", contract.UsageInvalid},
		{"encrypt in out --identity " + pipe, contract.UsageInvalid},
		{"encrypt in out", contract.UsageInvalid},
		{"decrypt in out", contract.UsageInvalid},
		{"encrypt in", contract.UsageInvalid},
		{"encrypt in out --recipient age-secret-key-1abc", client.CodeInvalidRecipient},
		{"decrypt text out --identity k", client.CodeInvalidFile},
		{"passphrase encrypt in out --passphrase-file none", client.CodeInvalidPassphrase},
		{"passphrase encrypt in out --passphrase-file two", client.CodeInvalidPassphrase},
		{"passphrase encrypt in out --passphrase-file nul", client.CodeInvalidPassphrase},
		{"passphrase encrypt in out --passphrase-file bad8", client.CodeInvalidPassphrase},
		{"passphrase decrypt in out --passphrase-file long", client.CodeInvalidPassphrase},
		{"passphrase encrypt in out --passphrase-file p --work-factor 0", contract.UsageInvalid},
		{"passphrase encrypt in out --passphrase-file p --work-factor 23", contract.UsageInvalid},
		{"passphrase encrypt in out --passphrase-file p --work-factor x", contract.UsageInvalid},
		{"passphrase decrypt in out --passphrase-file p --max-work-factor 31", contract.UsageInvalid},
		{"passphrase decrypt in out --passphrase-file p --max-work-factor 0", contract.UsageInvalid},
		{"passphrase decrypt in out --passphrase-file p --max-work-factor x", contract.UsageInvalid},
	} {
		t.Run(tc.line, func(t *testing.T) {
			providertest.Refuses(t, Provider, newCall(t, tc.line), contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, dir)
			noStage(t)
		})
	}
}

func TestEmptyContent(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"in": "", "k": "key", "p": "pass"})
	done(t, "encrypt in a --identity k", map[string]any{"input_bytes": int64(0)})
	done(t, "passphrase encrypt in b --passphrase-file p", nil)
	refusesTwice(t, "decrypt a out --identity k", client.CodeEmptyOutput)
	refusesTwice(t, "passphrase decrypt b out --passphrase-file p", client.CodeEmptyOutput)
	absent(t, "out")
}

func TestPermissions(t *testing.T) {
	useFake(t, "")
	inFolder(t, map[string]string{"in": "a", "k": "key", "shut/x": ""})
	if syscall.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	for path, mode := range map[string]uint32{"k": 0, "shut": 0o500} {
		if err := syscall.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	refusesTwice(t, "encrypt in out --identity k", client.CodePermissionDenied)
	refuses(t, "encrypt in shut/out --recipient a", client.CodePermissionDenied, contract.ExitUsage)
	if err := syscall.Chmod("shut", 0o700); err != nil {
		t.Fatal(err)
	}
}
