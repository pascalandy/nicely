package wrap

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

// PendingCheck describes one pre-flight condition still verified at publication time.
type PendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// Display clips and safely quotes untrusted paths or values for human text and errors.
func Display(value string) string { return strconv.QuoteToGraphic(i18n.Clip(value)) }

// PrintLine writes one human-facing status line when --json is off.
func PrintLine(call provider.Call, line string) {
	if !call.JSON && call.Stdout != nil {
		_, _ = fmt.Fprintln(call.Stdout, line)
	}
}

// Fail constructs a single-problem Outcome from catalog message and hint keys.
func Fail(call provider.Call, code contract.Code, msgKey, hintKey string, data map[string]any) contract.Outcome {
	p := resolvePrinter(call.Printer)
	return contract.Outcome{
		Errors: []contract.Problem{{
			Code:    code,
			Message: p.T(msgKey, data),
			Hint:    p.T(hintKey, data),
		}},
	}
}

// PendingWrite returns the standard dry-run publication check for FileOutput writes.
func PendingWrite(printer *i18n.Printer, overwrite bool) []PendingCheck {
	p := resolvePrinter(printer)
	if overwrite {
		return []PendingCheck{{ID: "publication.rename", Message: p.T("wrap.pending_rename")}}
	}
	return []PendingCheck{{ID: "publication.link", Message: p.T("wrap.pending_link")}}
}

// ConfirmOverwrite prompts interactively before replacing an existing destination path,
// or returns CONFIRMATION_REQUIRED in non-interactive mode.
func ConfirmOverwrite(ctx context.Context, call provider.Call, path string) (bool, contract.Outcome) {
	p := resolvePrinter(call.Printer)
	quoted := Display(path)
	if call.Mode != contract.Interactive {
		return false, contract.Outcome{Errors: []contract.Problem{{
			Code:    contract.ConfirmationRequired,
			Message: p.T("confirm.required", map[string]any{"Path": quoted}),
			Hint:    p.T("confirm.hint"),
		}}}
	}
	yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.T("confirm.overwrite", map[string]any{"Path": quoted}),
		Facts:    []tui.Fact{{Label: p.T("confirm.output"), Value: quoted}},
		Choices:  p.T("confirm.choices"),
		Yes:      p.T("confirm.yes"),
	})
	if err != nil {
		return false, runtime(p.T("outcome.runtime"), p)
	}
	if !yes {
		return false, contract.Outcome{Errors: []contract.Problem{{
			Code:    contract.ConfirmationRequired,
			Message: p.T("confirm.declined"),
			Hint:    p.T("confirm.hint"),
		}}}
	}
	return true, contract.Outcome{}
}

// Exec runs p through Run and returns the program's Ended state or a pre-run/signal Outcome.
func Exec(ctx context.Context, call provider.Call, p Program) (Ended, *contract.Outcome) {
	var ended Ended
	var ran bool
	outcome := Run(ctx, call, p, func(e Ended) contract.Outcome {
		ended, ran = e, true
		return contract.Outcome{}
	})
	if !ran {
		return Ended{}, &outcome
	}
	return ended, nil
}

// StreamFile streams p's stdout directly into a private 0o600 stage file via Exec.
func StreamFile(ctx context.Context, call provider.Call, p Program, stagePath string) (Ended, *contract.Outcome, error) {
	f, err := os.OpenFile(stagePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return Ended{}, nil, err
	}
	p.Stdout = f
	ended, problem := Exec(ctx, call, p)
	closeErr := f.Close()
	if problem != nil {
		return Ended{}, problem, nil
	}
	return ended, nil, closeErr
}
