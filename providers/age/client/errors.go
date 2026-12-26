package client

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// The own codes of the provider, as the manifest declares them.
const (
	CodeFileNotFound        contract.Code = "AGE_FILE_NOT_FOUND"
	CodePermissionDenied    contract.Code = "AGE_PERMISSION_DENIED"
	CodeInvalidRecipient    contract.Code = "AGE_INVALID_RECIPIENT"
	CodeMixedRecipients     contract.Code = "AGE_MIXED_RECIPIENTS"
	CodeInvalidIdentity     contract.Code = "AGE_INVALID_IDENTITY"
	CodeIdentityLocked      contract.Code = "AGE_IDENTITY_LOCKED"
	CodeInvalidPassphrase   contract.Code = "AGE_INVALID_PASSPHRASE_FILE"
	CodeNoMatch             contract.Code = "AGE_NO_MATCH"
	CodePassphraseRequired  contract.Code = "AGE_PASSPHRASE_REQUIRED"
	CodeIdentityRequired    contract.Code = "AGE_IDENTITY_REQUIRED"
	CodeWrongPassphrase     contract.Code = "AGE_WRONG_PASSPHRASE"
	CodeWorkFactorTooHigh   contract.Code = "AGE_WORK_FACTOR_TOO_HIGH"
	CodeInvalidFile         contract.Code = "AGE_INVALID_FILE"
	CodeEmptyOutput         contract.Code = "AGE_EMPTY_OUTPUT"
	CodePostQuantumRequired contract.Code = "AGE_POST_QUANTUM_REQUIRED"
	CodePluginMissing       contract.Code = "AGE_PLUGIN_MISSING"
	CodePluginFailed        contract.Code = "AGE_PLUGIN_FAILED"
	CodeOutputConflict      contract.Code = "AGE_OUTPUT_CONFLICT"
)

// WrapError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// CodeError is a refusal or a failure with a code. Text names its message and its hint in the catalog.
type CodeError struct {
	Code contract.Code
	Text string
	Path string
}

func (e *CodeError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

func fail(code contract.Code, text, path string) *CodeError {
	return &CodeError{Code: code, Text: text, Path: path}
}

// UsageError reports an argument or an option that no run accepts. Hint names its catalog entry.
type UsageError struct{ Hint, Detail string }

func (e *UsageError) Error() string { return e.Detail }

func invalid(hint, format string, args ...any) *UsageError {
	return &UsageError{hint, fmt.Sprintf(format, args...)}
}

// OverwriteError reports an existing file that the caller did not allow to replace.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "output exists: " + e.Path }

// failures maps the messages of age 1.4.0, as the runs in sources show them.
// Quoted text is already removed, so a name or a value of the caller decides nothing. The first match wins.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
	text    string
}{
	{regexp.MustCompile(`failed to (decrypt identity file|obtain passphrase): .*could not read passphrase`), CodeIdentityLocked, "identity_locked"},
	{regexp.MustCompile(`^(reading|internal error processing) "": .*failed to obtain public key`), CodeInvalidIdentity, "identity_public_key"},
	{regexp.MustCompile(`^(reading|internal error processing) "": `), CodeInvalidIdentity, "invalid_identity"},
	{regexp.MustCompile(`^failed to parse recipient file "": .*apparent identity found`), CodeInvalidRecipient, "recipient_secret"},
	{regexp.MustCompile(`^failed to parse recipient file "": `), CodeInvalidRecipient, "invalid_recipients_file"},
	{regexp.MustCompile(`^(unknown recipient type|malformed recipient|malformed SSH recipient|invalid recipient encoding|"" recipients were removed)`), CodeInvalidRecipient, "invalid_recipient"},
	{regexp.MustCompile(`^incompatible recipients: `), CodeMixedRecipients, "mixed_recipients"},
	{regexp.MustCompile(`^refusing to encrypt `), CodePostQuantumRequired, "post_quantum_encrypt"},
	{regexp.MustCompile(`^refusing to decrypt `), CodePostQuantumRequired, "post_quantum_decrypt"},
	{regexp.MustCompile(`^no identity matched any of the recipients`), CodeNoMatch, "no_match"},
	{regexp.MustCompile(`^file is passphrase-encrypted but identities were specified`), CodePassphraseRequired, "passphrase_required"},
	{regexp.MustCompile(`^batchpass plugin: file is not passphrase-encrypted`), CodeIdentityRequired, "identity_required"},
	{regexp.MustCompile(`^batchpass plugin: incorrect passphrase`), CodeWrongPassphrase, "wrong_passphrase"},
	{regexp.MustCompile(`^batchpass plugin: scrypt work factor too large`), CodeWorkFactorTooHigh, "work_factor_too_high"},
	{regexp.MustCompile(`^batchpass plugin: (scrypt work factor encoding invalid|invalid scrypt recipient block|failed to parse scrypt )`), CodeInvalidFile, "invalid_file"},
	{regexp.MustCompile(`^(failed to wrap key for recipient #\d+: )?batchpass plugin: failed to read line: EOF`), contract.Runtime, "passphrase_stopped"},
	{regexp.MustCompile(`^(failed to wrap key for recipient #\d+: )?[^ ]+ plugin: couldn't start plugin: "" plugin not found`), CodePluginMissing, "plugin_missing"},
	{regexp.MustCompile(`^(failed to wrap key for recipient #\d+: )?[^ ]+ plugin: `), CodePluginFailed, "plugin_failed"},
	{regexp.MustCompile(`^(failed to read header|failed to read nonce|invalid armor): `), CodeInvalidFile, "invalid_file"},
	{regexp.MustCompile(`^(failed to parse [^ ]+ recipient: |invalid [^ ]+ recipient( block)?(: |$)|encrypted value has unexpected length$)`), CodeInvalidFile, "invalid_file"},
	{regexp.MustCompile(`^(bad header MAC|unexpected EOF|failed to decrypt and authenticate payload chunk, .*)$`), CodeInvalidFile, "invalid_file"},
}

var (
	quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	// aboutFile starts each message that names a key file first.
	aboutFile = regexp.MustCompile(`^(?:failed to parse recipient file|reading|internal error processing) ("(?:[^"\\]|\\.)*")`)
	badSwitch = regexp.MustCompile(`^invalid AGE_PQC_REQUIRED value `)
	skipped   = regexp.MustCompile(`(?m)^age: warning: recipients file .*: ignoring unsupported SSH key`)
)

// mapStderr gives the typed error of a failed run. It never repeats the text of age, which can quote a key.
func mapStderr(input string, keyFiles []string, stderr []byte) error {
	line := ""
	for _, l := range strings.Split(string(stderr), "\n") {
		if after, ok := strings.CutPrefix(l, "age: error: "); ok {
			line = after
			break
		}
	}
	path := input
	if m := aboutFile.FindStringSubmatch(line); m != nil {
		if name, err := strconv.Unquote(m[1]); err == nil {
			if i := slices.IndexFunc(keyFiles, func(p string) bool { return platform.FileArg(p) == name }); i >= 0 {
				path = keyFiles[i]
			}
		}
	}
	line = quoted.ReplaceAllString(line, `""`)
	if badSwitch.MatchString(line) {
		return invalid("pqc_setting", "the variable AGE_PQC_REQUIRED has an unknown value")
	}
	for _, f := range failures {
		if f.pattern.MatchString(line) {
			return fail(f.code, f.text, path)
		}
	}
	return fail(contract.Runtime, "runtime", input)
}
