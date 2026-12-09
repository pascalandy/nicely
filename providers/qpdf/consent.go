package qpdf

import (
	"context"
	"os"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

// consent decides whether a write may replace what exists at output, as
// principle 4 says. --force answers yes. In a terminal, a run asks, and a
// dry run only reports the overwrite. Otherwise, a needed consent fails with
// CONFIRMATION_REQUIRED, in a dry run as in a run. replace is true when the
// write may replace a file.
func consent(ctx context.Context, call provider.Call, output string, needed bool) (replace bool, failure *contract.Outcome) {
	switch {
	case on(call, "force"):
		return true, nil
	case !needed:
		return false, nil
	case call.Mode != contract.Interactive:
		return false, confirmation(call, output)
	case on(call, "dry-run"):
		return false, nil
	}
	p := call.Printer
	yes, err := tui.Confirm(ctx, call.Stdin, call.Stderr, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("qpdf.output.question", map[string]any{"Path": output}),
		Choices:  p.T("qpdf.output.choices"),
		Yes:      p.T("qpdf.output.yes"),
	})
	if err != nil || !yes {
		return false, confirmation(call, output)
	}
	return true, nil
}

// confirmation returns CONFIRMATION_REQUIRED for a file that exists.
func confirmation(call provider.Call, output string) *contract.Outcome {
	data := map[string]any{"Path": output}
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.ConfirmationRequired, Message: call.Printer.T("qpdf.output.exists", data), Hint: call.Printer.T("qpdf.output.exists_hint", data)}}}
}
