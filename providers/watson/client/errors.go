package client

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// Codes that the provider owns.
const (
	CodeFolderNotFound   contract.Code = "WATSON_FOLDER_NOT_FOUND"
	CodeFileNotFound     contract.Code = "WATSON_FILE_NOT_FOUND"
	CodePermissionDenied contract.Code = "WATSON_PERMISSION_DENIED"
	CodeInvalidData      contract.Code = "WATSON_INVALID_DATA"
	CodeInvalidConfig    contract.Code = "WATSON_INVALID_CONFIG"
	CodeInvalidInput     contract.Code = "WATSON_INVALID_INPUT"
	CodeTimerRunning     contract.Code = "WATSON_TIMER_RUNNING"
	CodeNoTimer          contract.Code = "WATSON_NO_TIMER"
	CodeNoFrames         contract.Code = "WATSON_NO_FRAMES"
	CodeTimeConflict     contract.Code = "WATSON_TIME_CONFLICT"
	CodeFrameNotFound    contract.Code = "WATSON_FRAME_NOT_FOUND"
	CodeAmbiguousID      contract.Code = "WATSON_AMBIGUOUS_ID"
	CodeUnknownName      contract.Code = "WATSON_UNKNOWN_NAME"
	CodeMergeConflict    contract.Code = "WATSON_MERGE_CONFLICT"
	CodeDataChanged      contract.Code = "WATSON_DATA_CHANGED"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// SubjectError reports a refusal about one path, name, or value, under the code that names its fix.
type SubjectError struct {
	Code    contract.Code
	Subject string
}

func (e *SubjectError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// ConsentError reports a change that needs --force or a yes. Reason selects the text.
type ConsentError struct{ Reason, Subject string }

func (e *ConsentError) Error() string { return e.Reason + " needs a confirmation: " + e.Subject }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of Watson that no caller can fix with another argument.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "watson failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

var errShape = &RuntimeError{Err: errors.New("unexpected output")}

// exitError is a run of Watson that ended with an exit other than 0.
type exitError struct {
	exit           int
	stdout, stderr string
}

func (e *exitError) Error() string { return fmt.Sprintf("exit %d", e.exit) }

// asksForName is the question of confirm_new_project and confirm_new_tag. See Config in sources/watson-experiments.txt.
const asksForName = "does not exist yet. Create it?"

// unanswered reports a question that an empty stdin ended. See Merge in sources/watson-experiments.txt.
func (e *exitError) unanswered() bool {
	return e.exit == 1 && strings.TrimSpace(e.stderr) == "Aborted!"
}

// failures maps the messages of Watson. Each one stands in sources/watson-experiments.txt.
var failures = []struct {
	text string
	code contract.Code
}{
	{"is already started", CodeTimerRunning},
	{"Project already started:", CodeTimerRunning},
	{"No project started.", CodeNoTimer},
	{"No frames recorded yet.", CodeNoFrames},
	{"Task cannot start before the previous task ends.", CodeTimeConflict},
	{"Task cannot start in the future.", CodeTimeConflict},
	{"Task cannot end before it starts.", CodeTimeConflict},
	{"Task cannot end in the future.", CodeTimeConflict},
	{"Cannot parse config file:", CodeInvalidConfig},
}

// explain turns a failed run into a refusal. subject names what the caller changes.
func explain(err error, subject string) error {
	var ended *exitError
	if !errors.As(err, &ended) {
		return err
	}
	if ended.exit == 1 && strings.Contains(ended.stdout, asksForName) {
		return &ConsentError{Reason: "new_name", Subject: subject}
	}
	for _, known := range failures {
		if ended.exit == 1 && strings.HasPrefix(ended.stderr, "Error: ") && strings.Contains(ended.stderr, known.text) {
			return &SubjectError{Code: known.code, Subject: subject}
		}
	}
	return &RuntimeError{Err: err}
}

// fileError maps a failure of the file system.
func fileError(path string, missing contract.Code, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &SubjectError{Code: missing, Subject: path}
	case errors.Is(err, fs.ErrPermission):
		return &SubjectError{Code: CodePermissionDenied, Subject: path}
	case errors.Is(err, platform.ErrOutputChanged), errors.Is(err, fs.ErrExist):
		return &SubjectError{Code: CodeDataChanged, Subject: path}
	}
	return &RuntimeError{Err: err}
}
