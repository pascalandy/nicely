package client

import (
	"fmt"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

// Codes that the provider owns.
const (
	CodeInvalidExpression contract.Code = "QALCULATE_INVALID_EXPRESSION"
	CodeFunctionRefused   contract.Code = "QALCULATE_FUNCTION_REFUSED"
	CodeCommandRefused    contract.Code = "QALCULATE_COMMAND_REFUSED"
	CodeNotANumber        contract.Code = "QALCULATE_NOT_A_NUMBER"
	CodeNameNotFound      contract.Code = "QALCULATE_NAME_NOT_FOUND"
	CodeFileNotFound      contract.Code = "QALCULATE_FILE_NOT_FOUND"
	CodePermissionDenied  contract.Code = "QALCULATE_PERMISSION_DENIED"
	CodeInvalidText       contract.Code = "QALCULATE_INVALID_TEXT"
	CodeTimeLimit         contract.Code = "QALCULATE_TIME_LIMIT"
	// The last two codes are warnings, not errors.
	CodeNotice   contract.Code = "QALCULATE_NOTICE"
	CodeOldRates contract.Code = "QALCULATE_OLD_RATES"
)

// WrapOutcomeError carries an outcome that the SDK already built, such as PREREQ_MISSING or a signal.
type WrapOutcomeError struct{ Outcome contract.Outcome }

func (e *WrapOutcomeError) Error() string { return "wrapped program outcome" }

// SubjectError reports a refusal under the code that names its fix.
// Line is the line of a script, or 0 outside a script.
type SubjectError struct {
	Code            contract.Code
	Subject, Detail string
	Line            int
}

func (e *SubjectError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Subject) }

// UsageError reports an invalid argument. Field selects the hint.
type UsageError struct{ Field, Detail string }

func (e *UsageError) Error() string { return e.Detail }

// RuntimeError reports a failure of qalc that no rule maps.
type RuntimeError struct{ Err error }

func (e *RuntimeError) Error() string { return "qalc failed: " + e.Err.Error() }

func (e *RuntimeError) Unwrap() error { return e.Err }

// Messages of qalc, as sources/qalc-experiments.txt and sources/qalc-result-experiments.txt record them. All go to stdout.
const (
	errorPrefix   = "error: "
	warningPrefix = "warning: "
	aborted       = "aborted"
	// ambiguous opens the warning that qalc gives in a script, where it asks no question.
	ambiguous     = "The expression is ambiguous"
	unknownName   = "No function, variable, unit, or prefix with specified name exist."
	nothingListed = "No matching item found."
	listEnd       = "For more information about a specific function"
	// ratesQuestion ends without a line end, so the answer follows on its line.
	ratesQuestion = "Do you wish to update the exchange rates now? "
	// deletedNothing answers the marker that ends each line of a script.
	deletedNothing = "No user-defined variable or function with the specified name exist."
)

// failedCommands holds the answers of a script command that did nothing. They carry no prefix.
var failedCommands = []string{
	"Unrecognized option.", "Unrecognized assumption.", "Illegal base.", "Illegal value.", "Illegal name.",
	"The specified RPN stack index does not exist.", "The RPN stack only contains one value.", unknownName,
}

// emptyStack is a result of the command stack, and a failure of any other command.
const emptyStack = "The RPN stack is empty."

// commandFailed reads the first line that the command of a script printed.
func commandFailed(command, line string) bool {
	if line == emptyStack {
		return strings.TrimPrefix(command, "/") != "stack"
	}
	for _, answer := range failedCommands {
		if line == answer {
			return true
		}
	}
	return strings.HasSuffix(line, " requires at least one argument.")
}
