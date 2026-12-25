// Package client wraps GNU tar behind typed requests, errors, and safe publication.
package client

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/runner"
)

// Own codes of the provider.
const (
	CodeFileNotFound      contract.Code = "TAR_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "TAR_PERMISSION_DENIED"
	CodeInvalidArchive    contract.Code = "TAR_INVALID_ARCHIVE"
	CodeCompressedArchive contract.Code = "TAR_COMPRESSED_ARCHIVE"
	CodeUnsafeMember      contract.Code = "TAR_UNSAFE_MEMBER"
	CodeMemberNotFound    contract.Code = "TAR_MEMBER_NOT_FOUND"
	CodeMemberLinked      contract.Code = "TAR_MEMBER_LINKED"
	CodeEmptyOutput       contract.Code = "TAR_EMPTY_OUTPUT"
	CodeOutputExists      contract.Code = "TAR_OUTPUT_EXISTS"
	CodeUnsupportedFile   contract.Code = "TAR_UNSUPPORTED_FILE"
	CodeFormatLimit       contract.Code = "TAR_FORMAT_LIMIT"
	CodeInputChanged      contract.Code = "TAR_INPUT_CHANGED"
	CodeOutputConflict    contract.Code = "TAR_OUTPUT_CONFLICT"
)

// Reason selects the message and the hint of an error in the catalog.
type Reason string

// Each reason belongs to one code.
const (
	FileNotFound      Reason = "file_not_found"
	PermissionDenied  Reason = "permission_denied"
	InvalidArchive    Reason = "invalid_archive"
	TrailingData      Reason = "trailing_data"
	CompressedArchive Reason = "compressed_archive"
	UnsafeMember      Reason = "unsafe_member"
	MemberNotFound    Reason = "member_not_found"
	MemberLinked      Reason = "member_linked"
	EmptyOutput       Reason = "empty_output"
	OutputExists      Reason = "output_exists"
	UnsupportedFile   Reason = "unsupported_file"
	FormatLimit       Reason = "format_limit"
	DeleteLimit       Reason = "delete_limit"
	InputChanged      Reason = "input_changed"
	OutputConflict    Reason = "output_conflict"
	OverwriteRequired Reason = "overwrite_required"
	BadInput          Reason = "bad_input"
	BadOutput         Reason = "bad_output"
	BadFolder         Reason = "bad_folder"
	SamePath          Reason = "same_path"
	OutputInside      Reason = "output_inside"
	MemberNotFile     Reason = "member_not_file"
)

var codes = map[Reason]contract.Code{
	FileNotFound: CodeFileNotFound, PermissionDenied: CodePermissionDenied,
	InvalidArchive: CodeInvalidArchive, TrailingData: CodeInvalidArchive, CompressedArchive: CodeCompressedArchive,
	UnsafeMember: CodeUnsafeMember, MemberNotFound: CodeMemberNotFound, MemberLinked: CodeMemberLinked,
	EmptyOutput: CodeEmptyOutput, OutputExists: CodeOutputExists, UnsupportedFile: CodeUnsupportedFile,
	FormatLimit: CodeFormatLimit, DeleteLimit: CodeFormatLimit, InputChanged: CodeInputChanged, OutputConflict: CodeOutputConflict,
	OverwriteRequired: contract.ConfirmationRequired,
	BadInput:          contract.UsageInvalid, BadOutput: contract.UsageInvalid, BadFolder: contract.UsageInvalid,
	SamePath: contract.UsageInvalid, OutputInside: contract.UsageInvalid, MemberNotFile: contract.UsageInvalid,
}

// SubjectError is a refusal. Subject is the path or the member that it names.
type SubjectError struct {
	Reason  Reason
	Subject string
}

func (e *SubjectError) Error() string { return string(e.Reason) + ": " + e.Subject }

// Code returns the code of the refusal.
func (e *SubjectError) Code() contract.Code { return codes[e.Reason] }

// WrapOutcomeError carries an outcome that is already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// RuntimeError is a failure that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "tar failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

func refuse(reason Reason, subject string) error { return &SubjectError{reason, subject} }

func broken(text string) error { return &RuntimeError{errors.New(text)} }

func isTyped(err error) bool {
	var subject *SubjectError
	var wrapped *WrapOutcomeError
	var failed *RuntimeError
	return errors.As(err, &subject) || errors.As(err, &wrapped) || errors.As(err, &failed)
}

// stopped reports the signal that ended ctx, or nil.
func stopped(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return &WrapOutcomeError{contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
}

// fileError maps a failed file operation. Any other failure gets the reason of the caller.
func fileError(err error, path string, other Reason) error {
	switch {
	case isTyped(err):
		return err
	case errors.Is(err, fs.ErrNotExist):
		return refuse(FileNotFound, path)
	case errors.Is(err, fs.ErrPermission):
		return refuse(PermissionDenied, path)
	case other == "":
		return &RuntimeError{err}
	}
	return refuse(other, path)
}

// outputError maps a failure of platform.FileOutput.
func outputError(err error, path string, other Reason) error {
	switch {
	case isTyped(err):
		return err
	case errors.Is(err, fs.ErrExist):
		return refuse(OverwriteRequired, path)
	case errors.Is(err, platform.ErrOutputChanged):
		return refuse(OutputConflict, path)
	case errors.Is(err, fs.ErrPermission):
		return refuse(PermissionDenied, path)
	case other == "":
		return &RuntimeError{err}
	}
	return refuse(other, path)
}

// diagnostics maps the end of a stderr line. sources/tar-experiments.txt shows each one.
var diagnostics = []struct {
	suffix string
	reason Reason
}{
	{": Not found in archive", MemberNotFound},
	{": No such file or directory", FileNotFound},
	{": Permission denied", PermissionDenied},
	{": file name is too long (cannot be split); not dumped", FormatLimit},
	{": link name is too long; not dumped", FormatLimit},
	{": socket ignored", UnsupportedFile},
	{": file changed as we read it", InputChanged},
	{"This does not look like a tar archive", InvalidArchive},
	{"Unexpected EOF in archive", InvalidArchive},
	{"Skipping to next header", InvalidArchive},
	{"rmtlseek not stopped at a record boundary", InvalidArchive},
}

// speaker is what tar writes before a message: its own path, as the runner starts it.
var speaker = regexp.MustCompile(`^(?:/.*?/)?tar: `)

// messages returns each line of stderr without the name of the program.
func messages(stderr []byte) []string {
	lines := strings.Split(strings.TrimSuffix(string(stderr), "\n"), "\n")
	for i, line := range lines {
		lines[i] = speaker.ReplaceAllString(line, "")
	}
	return lines
}

// diagnose returns the refusal of the first known line, or nil.
func diagnose(subject string, stderr []byte) error {
	for _, line := range messages(stderr) {
		for _, rule := range diagnostics {
			head, found := strings.CutSuffix(line, rule.suffix)
			if !found {
				continue
			}
			if rule.reason != InvalidArchive {
				name := head
				for _, action := range []string{": Cannot open", ": Cannot stat"} {
					name = strings.TrimSuffix(name, action)
				}
				if plain, rest, ok := cString(name); ok && rest == "" {
					name = plain
				}
				if name != "" && !strings.Contains(name, stagePrefix) {
					subject = name
				}
			}
			return refuse(rule.reason, subject)
		}
	}
	return nil
}

func failure(subject string, stderr []byte) error {
	if err := diagnose(subject, stderr); err != nil {
		return err
	}
	return broken("unknown message")
}
