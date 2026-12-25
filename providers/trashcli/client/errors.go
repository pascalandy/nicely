package client

import (
	"bytes"
	"fmt"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeFileNotFound     contract.Code = "TRASHCLI_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "TRASHCLI_PERMISSION_DENIED"
	CodeProtectedPath    contract.Code = "TRASHCLI_PROTECTED_PATH"
	CodeNoTrashFolder    contract.Code = "TRASHCLI_NO_TRASH_FOLDER"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// PathError reports a refusal about one path, under the code that names its fix.
type PathError struct {
	Code contract.Code
	Path string
}

func (e *PathError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Path) }

// UsageError reports an invalid argument. Hint selects the hint.
type UsageError struct{ Hint, Path string }

func (e *UsageError) Error() string { return e.Hint + ": " + e.Path }

// RuntimeError reports a failure that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "trash-put failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// failureRules maps the messages that sources/trash-put-runs.txt records, in order.
// A failed move leaves a copy in the trash, so it always comes before the volume rule.
var failureRules = []struct {
	pattern string
	code    contract.Code
}{
	{"cannot trash non existent", CodeFileNotFound},
	{"because failed to move", contract.Runtime},
	{"trash dir and file to be trashed are not in the same volume", CodeNoTrashFolder},
}

// mapFailure reads the stderr of a refused operand. The operand leaves the text first,
// so its name never matches a rule. After a home fallback, the volume rule tells nothing new.
func mapFailure(req Request, operand string, exit int, stderr []byte) error {
	if exit == 74 {
		text := bytes.ReplaceAll(stderr, []byte(operand), nil)
		for _, rule := range failureRules {
			if bytes.Contains(text, []byte(rule.pattern)) {
				if rule.code == contract.Runtime || rule.code == CodeNoTrashFolder && req.HomeFallback {
					break
				}
				return &PathError{Code: rule.code, Path: req.Path}
			}
		}
	}
	return &RuntimeError{Err: fmt.Errorf("unmapped exit %d", exit)}
}
