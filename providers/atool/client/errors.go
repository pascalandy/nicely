package client

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// The own codes of the provider, as the manifest declares them.
const (
	CodeFileNotFound      contract.Code = "ATOOL_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "ATOOL_PERMISSION_DENIED"
	CodeInvalidArchive    contract.Code = "ATOOL_INVALID_ARCHIVE"
	CodeEncrypted         contract.Code = "ATOOL_ENCRYPTED"
	CodeUnsafeArchive     contract.Code = "ATOOL_UNSAFE_ARCHIVE"
	CodeUnsupportedFormat contract.Code = "ATOOL_UNSUPPORTED_FORMAT"
	CodeUnsupported       contract.Code = "ATOOL_UNSUPPORTED"
	CodeMemberNotFound    contract.Code = "ATOOL_MEMBER_NOT_FOUND"
	CodeNotPrintable      contract.Code = "ATOOL_NOT_PRINTABLE"
	CodeOutputExists      contract.Code = "ATOOL_OUTPUT_EXISTS"
	CodeOutputConflict    contract.Code = "ATOOL_OUTPUT_CONFLICT"
)

// WrapError carries an outcome of the SDK, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "wrapped program outcome" }

// CodeError is a refusal with an own code. Text names its message and its hint in the catalog.
type CodeError struct {
	Code   contract.Code
	Text   string
	Path   string
	Detail string
}

func (e *CodeError) Error() string { return fmt.Sprintf("%s: %s: %s", e.Code, e.Path, e.Detail) }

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

// failures maps the messages of the helpers, as sources/atool-experiments.txt and sources/atool-review-runs.txt show them.
// The first match wins. atool writes its own message right after the last one of unrar, without a line end.
var failures = []struct {
	pattern *regexp.Regexp
	code    contract.Code
	text    string
}{
	{regexp.MustCompile(`(?m)No space left on device|: cannot execute - `), contract.Runtime, "runtime"},
	{regexp.MustCompile(`(?m)^\s*skipping: .* unable to get password$|^Break signaled$`), CodeEncrypted, "encrypted"},
	{damaged(`(gzip|xz|lzma): (.*: )?([Uu]nexpected end of |not in gzip format|invalid compressed data--|decompression OK, trailing garbage ignored|header checksum |corrupt input|compressed with \d+ bits|warning, unknown flags )`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`(xz|lzma): (.*: )?(File format not recognized|Compressed data is corrupt)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`bzip2: (.*: )?(Compressed file ends unexpectedly|Data integrity error when |trailing garbage after EOF ignored|.* is not a bzip2 file)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`lzop: (unexpected end of file: |.*: (Compressed data violation|Checksum error|lzop file corrupted|header corrupted|not a lzop file|you need a newer version of lzop|block size too small|warning: ignoring trailing garbage))`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`tar: (Unexpected EOF|This does not look like|Skipping to next header|A lone zero block)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`cpio: (premature end of |malformed header: |warning: skipped \d+ bytes? of junk)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`ar: .*(file format not recognized|is not a valid archive)$`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`(\s+End-of-central-directory signature not found|warning \[.*\]: +(zipfile is empty$|\d+ extra bytes? at beginning)|error \[.*\]: +missing \d+ bytes? in zipfile)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`(.* bad CRC [0-9a-f]+ |file #\d+: +bad zipfile offset|error: invalid zip file with overlapped components|error: not enough memory for bomb detection)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`(Open ERROR: Cannot open the file as |ERROR: Data Error|ERROR: CRC Failed)`), CodeInvalidArchive, "invalid_archive"},
	{damaged(`(Unexpected end of archive|Is not archive|Main archive header is corrupt|Corrupt header is found|Unknown method in |.* - (the file header is corrupt|checksum error)(atool: .*)?$)`), CodeInvalidArchive, "invalid_archive"},
}

func damaged(line string) *regexp.Regexp { return regexp.MustCompile(`(?m)^` + line) }

// diffTrouble is a comparison that failed. atool hides the exit of diff.
var diffTrouble = regexp.MustCompile(`(?m)^diff: `)

// benign holds the messages that a good run writes.
var benign = regexp.MustCompile(`^(\s*|\d+ blocks?|.*: extracted to .*|tar: Removing leading .*|tar: Ignoring unknown extended header keyword .*|tar: .*: (implausibly old time stamp|time stamp) .*)$`)

// unexpected gives the lines of stderr that a good run does not write.
func unexpected(stderr string) string {
	var kept []string
	for line := range strings.SplitSeq(stderr, "\n") {
		if !benign.MatchString(line) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func mapStderr(input, messages string) error {
	for _, f := range failures {
		if f.pattern.MatchString(messages) {
			return fail(f.code, f.text, input)
		}
	}
	return fail(contract.Runtime, "runtime", input)
}

// errShape reports an answer of atool, or a result on disk, that differs from what the call promised.
func errShape(input, format string, args ...any) error {
	e := fail(contract.Runtime, "runtime", input)
	e.Detail = fmt.Sprintf(format, args...)
	return e
}

// packing keeps a refusal out of a check of our own result. The caller gave no archive there, so it is a failure of the run.
func packing(output string, err error) error {
	if refusal, ok := errors.AsType[*CodeError](err); ok {
		return errShape(output, "%s", refusal)
	}
	return err
}
