package qpdf

import (
	"context"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

// consent decides whether a write may replace the paths that exist, as
// principle 4 says. --force answers yes. In a terminal, a run asks, and a
// dry run only reports the overwrite. Otherwise, a needed consent fails with
// CONFIRMATION_REQUIRED, in a dry run as in a run. replace is true when the
// write may replace a file.
func consent(ctx context.Context, call provider.Call, paths []string) (replace bool, failure *contract.Outcome) {
	switch {
	case on(call, "force"):
		return true, nil
	case len(paths) == 0:
		return false, nil
	case call.Mode != contract.Interactive:
		return false, confirmation(call, paths)
	case on(call, "dry-run"):
		return false, nil
	}
	p := call.Printer
	yes, err := tui.Confirm(ctx, call.Stdin, call.Stderr, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("qpdf.output.question", map[string]any{"Path": strings.Join(paths, ", ")}),
		Choices:  p.T("qpdf.output.choices"),
		Yes:      p.T("qpdf.output.yes"),
	})
	if err != nil || !yes {
		return false, confirmation(call, paths)
	}
	return true, nil
}

// confirmation returns CONFIRMATION_REQUIRED for the paths that exist.
func confirmation(call provider.Call, paths []string) *contract.Outcome {
	data := map[string]any{"Path": strings.Join(paths, ", ")}
	return &contract.Outcome{Errors: []contract.Problem{{Code: contract.ConfirmationRequired, Message: call.Printer.T("qpdf.output.exists", data), Hint: call.Printer.T("qpdf.output.exists_hint", data)}}}
}
