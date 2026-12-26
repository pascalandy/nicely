package client

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Own codes of the provider.
const (
	CodeDatabaseNotFound  contract.Code = "BUKU_DATABASE_NOT_FOUND"
	CodeDatabaseEncrypted contract.Code = "BUKU_DATABASE_ENCRYPTED"
	CodeDatabaseInvalid   contract.Code = "BUKU_DATABASE_INVALID"
	CodeDatabaseLocked    contract.Code = "BUKU_DATABASE_LOCKED"
	CodePermissionDenied  contract.Code = "BUKU_PERMISSION_DENIED"
	CodeBookmarkNotFound  contract.Code = "BUKU_BOOKMARK_NOT_FOUND"
	CodeURLExists         contract.Code = "BUKU_URL_EXISTS"
	CodeTagNotFound       contract.Code = "BUKU_TAG_NOT_FOUND"
	CodeFileNotFound      contract.Code = "BUKU_FILE_NOT_FOUND"
	CodeInputInvalid      contract.Code = "BUKU_INPUT_INVALID"
	CodeNoBookmarks       contract.Code = "BUKU_NO_BOOKMARKS"
	CodeFormatUnfit       contract.Code = "BUKU_FORMAT_UNFIT"
	CodeConflict          contract.Code = "BUKU_CONFLICT"
	// CodeExportChanged is a warning.
	CodeExportChanged contract.Code = "BUKU_EXPORT_CHANGED"
)

// WrapError carries an outcome that the SDK decided, such as PREREQ_MISSING or a signal.
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "the run of buku stopped" }

// CodeError is a refusal with a code of the provider. Detail names the path, the index, or the value.
type CodeError struct {
	Code   contract.Code
	Detail string
}

func (e *CodeError) Error() string { return string(e.Code) + ": " + e.Detail }

// InvalidError reports a bad value of the caller. Hint names its hint in the catalog.
type InvalidError struct{ Hint, Detail string }

func (e *InvalidError) Error() string { return e.Hint + ": " + e.Detail }

// ConsentError reports a deletion without an authorization.
type ConsentError struct{ Count int }

func (e *ConsentError) Error() string { return "confirmation required" }

// OverwriteError reports an output that exists.
type OverwriteError struct{ Path string }

func (e *OverwriteError) Error() string { return "output exists: " + e.Path }

var errShape = errors.New("unexpected answer of buku")

// failures holds each message of buku or of SQLite that names a cause. sources/buku-runs.txt and
// sources/buku-access-runs.txt show them. buku exits 0 for most of them.
var failures = []struct {
	text string
	code contract.Code
}{
	{"database is locked", CodeDatabaseLocked},
	{"readonly database", CodePermissionDenied},
	{"unable to open database file", CodePermissionDenied},
	{"[Errno 13] Permission denied", CodePermissionDenied},
	{"file is not a database", CodeDatabaseInvalid},
	{"database disk image is malformed", CodeDatabaseInvalid},
}

// mapFailure gives the cause of a failed run. A message without a row stays a runtime failure.
func mapFailure(text, subject string) error {
	if strings.Contains(text, "user-defined function raised exception") {
		return &InvalidError{Hint: "regex", Detail: subject}
	}
	for _, f := range failures {
		if strings.Contains(text, f.text) {
			return &CodeError{Code: f.code, Detail: subject}
		}
	}
	return errShape
}

func outputError(path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{Path: path}
	case errors.Is(err, platform.ErrOutputChanged):
		return &CodeError{Code: CodeConflict, Detail: path}
	case errors.Is(err, fs.ErrPermission):
		return &CodeError{Code: CodePermissionDenied, Detail: path}
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid):
		return &InvalidError{Hint: "output", Detail: path}
	}
	return err
}
