package client

import (
	"context"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// The jobs of this file only read their input, as the topic inspection of
// qpdf says, so no output file follows the options.

// read runs a job, then decodes its stdout. A decoder that fails gives
// RUNTIME, so a drifted output never reads as a success.
func read[T any](ctx context.Context, call provider.Call, j Job, parse func(Reply) (T, bool)) (T, []contract.Problem, *contract.Outcome) {
	var zero T
	reply, failure := Exec(ctx, call, j)
	if failure != nil {
		return zero, nil, failure
	}
	v, ok := parse(reply)
	if !ok {
		return zero, nil, Drift(call, j.Input)
	}
	return v, reply.Warnings, nil
}

// Drift returns the RUNTIME outcome of an answer of qpdf whose shape
// drifted from the intake, the compensation of the gap no-machine-output.
func Drift(call provider.Call, input string) *contract.Outcome {
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.Runtime, Message: call.Printer.T("qpdf.error.drift", map[string]any{"Input": input}), Hint: call.Printer.T("qpdf.error.drift_hint")}}}
}

// Check runs --check with the limits.
func Check(ctx context.Context, call provider.Call, in Input, l Limits) (CheckReport, []contract.Problem, *contract.Outcome) {
	j := job(in, append(l.args(), "--check")...)
	j.Check = true
	return read(ctx, call, j, func(r Reply) (CheckReport, bool) {
		return parseCheck(r.Stdout, append(append([]string{}, r.WarningLines...), r.Findings...))
	})
}

// LinearizationCheck runs --check-linearization. Its warnings are the
// problems of the linearization data, as the experiment on lbad.pdf shows.
func LinearizationCheck(ctx context.Context, call provider.Call, in Input) (LinearizationReport, *contract.Outcome) {
	report, _, failure := read(ctx, call, job(in, "--check-linearization"), func(r Reply) (LinearizationReport, bool) {
		return parseLinearization(r.Stdout, r.WarningLines)
	})
	return report, failure
}

// LinearizationShow runs --show-linearization, whose text is the result.
func LinearizationShow(ctx context.Context, call provider.Call, in Input) (string, []contract.Problem, *contract.Outcome) {
	return read(ctx, call, job(in, "--show-linearization"), func(r Reply) (string, bool) { return string(r.Stdout), len(r.Stdout) > 0 })
}

// EncryptionShow runs --show-encryption, with --show-encryption-key when
// key is set.
func EncryptionShow(ctx context.Context, call provider.Call, in Input, key bool) (Encryption, []contract.Problem, *contract.Outcome) {
	j := job(in, when([]string{"--show-encryption"}, "--show-encryption-key", key)...)
	return read(ctx, call, j, func(r Reply) (Encryption, bool) { return parseEncryption(r.Stdout) })
}

// IsEncrypted runs --is-encrypted, whose exit is its answer: 0 when the
// file is encrypted, and 2 when it is not.
func IsEncrypted(ctx context.Context, call provider.Call, path string) (bool, []contract.Problem, *contract.Outcome) {
	j := job(Input{Path: path}, "--is-encrypted")
	j.Status = true
	return read(ctx, call, j, func(r Reply) (bool, bool) { return r.Exit == 0, r.Exit == 0 || r.Exit == 2 })
}

// Password is the input of --requires-password, with the options that set
// how qpdf reads the password.
type Password struct {
	Input
	Mode       string
	HexKey     bool
	NoRecovery bool
}

// PasswordStatus is the answer of --requires-password.
type PasswordStatus struct {
	Encrypted bool `json:"encrypted"`
	Correct   bool `json:"password_correct"`
}

// PasswordCheck runs --requires-password, whose exit is its answer, as the
// option --requires-password of qpdf says. Exit 3 means that the password is
// correct. Exit 0 means that another one is required. Exit 2 means that the
// file is not encrypted.
func PasswordCheck(ctx context.Context, call provider.Call, p Password) (PasswordStatus, []contract.Problem, *contract.Outcome) {
	args := value([]string{"--requires-password"}, "--password-mode", p.Mode)
	args = when(args, "--password-is-hex-key", p.HexKey)
	args = when(args, "--suppress-password-recovery", p.NoRecovery)
	j := job(p.Input, args...)
	j.Status = true
	return read(ctx, call, j, func(r Reply) (PasswordStatus, bool) {
		switch r.Exit {
		case 0:
			return PasswordStatus{Encrypted: true}, true
		case 2:
			return PasswordStatus{Correct: true}, true
		case 3:
			return PasswordStatus{Encrypted: true, Correct: true}, true
		}
		return PasswordStatus{}, false
	})
}

// PageCount runs --show-npages.
func PageCount(ctx context.Context, call provider.Call, in Input) (int, []contract.Problem, *contract.Outcome) {
	return read(ctx, call, job(in, "--show-npages"), func(r Reply) (int, bool) { return parseCount(r.Stdout) })
}

// PageList runs --show-pages, with --with-images when images is set.
func PageList(ctx context.Context, call provider.Call, in Input, images bool) ([]Page, []contract.Problem, *contract.Outcome) {
	j := job(in, when([]string{"--show-pages"}, "--with-images", images)...)
	return read(ctx, call, j, func(r Reply) ([]Page, bool) { return parsePages(r.Stdout) })
}

// XrefList runs --show-xref.
func XrefList(ctx context.Context, call provider.Call, in Input) ([]XrefEntry, []contract.Problem, *contract.Outcome) {
	return read(ctx, call, job(in, "--show-xref"), func(r Reply) ([]XrefEntry, bool) { return parseXref(r.Stdout) })
}

// ObjectShow runs --show-object, whose text is the object. An object that
// the file lacks prints null, as the experiment of --show-object=99 shows.
func ObjectShow(ctx context.Context, call provider.Call, in Input, object string) (string, []contract.Problem, *contract.Outcome) {
	return read(ctx, call, job(in, "--show-object="+object), func(r Reply) (string, bool) { return string(r.Stdout), len(r.Stdout) > 0 })
}

// AttachmentList runs --list-attachments, with --verbose when details is
// set.
func AttachmentList(ctx context.Context, call provider.Call, in Input, details bool) ([]Attachment, []contract.Problem, *contract.Outcome) {
	j := job(in, when([]string{"--list-attachments"}, "--verbose", details)...)
	return read(ctx, call, j, func(r Reply) ([]Attachment, bool) { return parseAttachments(r.Stdout) })
}
