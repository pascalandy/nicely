package eagle

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/providers/eagle/batch"
	"github.com/pascalandy/nicely/providers/eagle/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/tui"
)

const maxPromptFileBytes = 64 << 10

func urlErrorReason(p *i18n.Printer, err error) string {
	switch {
	case errors.Is(err, client.ErrURLEmpty):
		return p.T("eagle.error.url_empty", nil)
	case errors.Is(err, client.ErrURLSyntax):
		return p.T("eagle.error.url_syntax", nil)
	case errors.Is(err, client.ErrURLScheme):
		return p.T("eagle.error.url_scheme", nil)
	case errors.Is(err, client.ErrURLHostEmpty):
		return p.T("eagle.error.url_host_empty", nil)
	case errors.Is(err, client.ErrURLCredentials):
		return p.T("eagle.error.url_credentials", nil)
	default:
		return p.T("eagle.error.url_syntax", nil)
	}
}

func readPromptFile(call provider.Call, path string) (string, *contract.Problem) {
	p := call.Printer
	displayPath := provider.DisplayPath(path)
	failKey := func(key string, extra fields) *contract.Problem {
		data := fields{"Path": displayPath}
		for k, v := range extra {
			data[k] = v
		}
		return &contract.Problem{
			Code:    codePromptInvalid,
			Message: p.T(key, data),
			Hint:    p.T("eagle.hint.prompt_invalid", nil),
		}
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", failKey("eagle.error.prompt_invalid", fields{"Detail": i18n.Clip(err.Error())})
	}
	if !info.Mode().IsRegular() {
		return "", failKey("eagle.error.prompt_not_regular", nil)
	}
	if info.Size() == 0 {
		return "", failKey("eagle.error.prompt_empty", nil)
	}
	if info.Size() > maxPromptFileBytes {
		return "", failKey("eagle.error.prompt_too_large", fields{"MaxBytes": maxPromptFileBytes})
	}
	f, err := os.Open(path)
	if err != nil {
		return "", failKey("eagle.error.prompt_invalid", fields{"Detail": i18n.Clip(err.Error())})
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, maxPromptFileBytes+1))
	if err != nil {
		return "", failKey("eagle.error.prompt_invalid", fields{"Detail": i18n.Clip(err.Error())})
	}
	if len(raw) > maxPromptFileBytes {
		return "", failKey("eagle.error.prompt_too_large", fields{"MaxBytes": maxPromptFileBytes})
	}
	if !utf8.Valid(raw) {
		return "", failKey("eagle.error.prompt_invalid_utf8", nil)
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "", failKey("eagle.error.prompt_whitespace", nil)
	}
	return text, nil
}

func confirmReplace(ctx context.Context, call provider.Call, plan *batch.PlanResult) *contract.Problem {
	if plan.Counts.ToReplace == 0 || call.Flags["force"] == "true" {
		return nil
	}
	p := call.Printer
	folder := provider.Display(plan.Folder.Path)
	if call.Mode != contract.Interactive {
		return &contract.Problem{
			Code:    contract.ConfirmationRequired,
			Message: p.N("eagle.confirm.required", plan.Counts.ToReplace, fields{"Folder": folder}),
			Hint:    p.T("eagle.hint.confirm_replace", nil),
		}
	}
	yes, err := tui.Confirm(ctx, call.Stdin, call.Stdout, os.Getenv("NO_COLOR") != "", tui.Confirmation{
		Question: p.N("eagle.confirm.question", plan.Counts.ToReplace),
		Facts: []tui.Fact{
			{Label: p.T("eagle.confirm.fact_folder", nil), Value: folder},
			{Label: p.T("eagle.confirm.fact_items", nil), Value: strconv.Itoa(plan.Counts.ToReplace)},
			{Label: p.T("eagle.confirm.fact_backup", nil), Value: p.T("eagle.confirm.backup_none", nil)},
		},
		Choices: p.T("eagle.confirm.choices", nil),
		Yes:     p.T("eagle.confirm.yes", nil),
	})
	switch {
	case err != nil:
		return &contract.Problem{
			Code:    contract.Runtime,
			Message: p.T("eagle.error.runtime", fields{"Detail": i18n.Clip(err.Error())}),
			Hint:    p.T("eagle.hint.runtime", nil),
		}
	case !yes:
		return &contract.Problem{
			Code:    contract.ConfirmationRequired,
			Message: p.T("eagle.confirm.declined", nil),
			Hint:    p.T("eagle.hint.confirm_replace", nil),
		}
	default:
		return nil
	}
}

func formatProgressLine(p *i18n.Printer, done, total int, item client.EagleItem, status string) string {
	statusKey := "eagle.progress.status." + status
	switch status {
	case "described", "replaced", "already_tagged", "concurrent_edit", "failed":
	default:
		statusKey = "eagle.progress.status.failed"
	}
	return p.T("eagle.progress.line", fields{
		"Done":   done,
		"Total":  total,
		"Name":   provider.Display(item.Name),
		"ID":     provider.Display(item.ID),
		"Status": p.T(statusKey, nil),
	})
}
