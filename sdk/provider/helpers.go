package provider

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/tui"
)

var (
	helperPrinterOnce sync.Once
	helperPrinterVal  *i18n.Printer
)

func resolveHelperPrinter(printer *i18n.Printer) *i18n.Printer {
	if printer != nil {
		return printer
	}
	helperPrinterOnce.Do(func() {
		catalogs, err := i18n.Load(i18n.Locales())
		if err != nil {
			panic(err)
		}
		helperPrinterVal = catalogs.Printer("en")
	})
	return helperPrinterVal
}

// PendingCheck describes one pre-flight condition still verified at publication time.
type PendingCheck struct {
	ID      string `json:"id"`
	Message string `json:"message"`
}

// Display clips and safely quotes untrusted paths or values for human text and errors.
func Display(value string) string { return strconv.QuoteToGraphic(i18n.Clip(value)) }

// DisplayPath quotes a file path, preserving its end when clipped.
func DisplayPath(path string) string { return strconv.QuoteToGraphic(i18n.ClipPath(path)) }

// PrintLine writes one human-facing status line when --json is off.
func PrintLine(call Call, line string) {
	if !call.JSON && call.Stdout != nil {
		_, _ = fmt.Fprintln(call.Stdout, line)
	}
}

// Fail constructs a single-problem Outcome from catalog message and hint keys.
func Fail(call Call, code contract.Code, msgKey, hintKey string, data map[string]any) contract.Outcome {
	p := resolveHelperPrinter(call.Printer)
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
	p := resolveHelperPrinter(printer)
	if overwrite {
		return []PendingCheck{{ID: "publication.rename", Message: p.T("provider.pending_rename")}}
	}
	return []PendingCheck{{ID: "publication.link", Message: p.T("provider.pending_link")}}
}

// PendingWriteWith lists the publication check first, followed by checks deferred to execution.
func PendingWriteWith(p *i18n.Printer, overwrite bool, extra ...PendingCheck) []PendingCheck {
	return append(PendingWrite(p, overwrite), extra...)
}

// ConfirmOverwrite prompts interactively before replacing an existing destination path,
// or returns CONFIRMATION_REQUIRED in non-interactive mode.
func ConfirmOverwrite(ctx context.Context, call Call, path string) (bool, contract.Outcome) {
	p := resolveHelperPrinter(call.Printer)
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
		return false, contract.Outcome{Errors: []contract.Problem{{
			Code:    contract.Runtime,
			Message: p.T("outcome.runtime"),
			Hint:    p.T("outcome.check_hint"),
		}}}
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
