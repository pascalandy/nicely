// Package tesseract provides local OCR and Tesseract listing commands through Nicely.
package tesseract

import (
	"context"
	"embed"
	"errors"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/providers/tesseract/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

//go:embed manifest.toml
var manifest []byte

//go:embed locales/*.toml
var locales embed.FS

//go:embed skill
var skill embed.FS

// Provider registers the tesseract commands and their catalogs.
var Provider = provider.Provider{
	Manifest: manifest,
	Locales:  locales,
	Skill:    skill,
	Handlers: map[string]provider.Handler{
		"tesseract text":       handleOCR(client.FormatText),
		"tesseract hocr":       handleOCR(client.FormatHOCR),
		"tesseract tsv":        handleOCR(client.FormatTSV),
		"tesseract alto":       handleOCR(client.FormatALTO),
		"tesseract pdf":        handleOCR(client.FormatPDF),
		"tesseract languages":  handleLanguages,
		"tesseract parameters": handleParameters,
		"tesseract fonts":      handleFonts,
	},
}

type fields = map[string]any

func newClient() client.Client { return client.Client{Manifest: manifest} }

func argAt(args []string, i int) string {
	if i < 0 || i >= len(args) {
		return ""
	}
	return args[i]
}

func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var notFound *client.FileNotFoundError
	if errors.As(err, &notFound) {
		return provider.Fail(call, client.CodeFileNotFound, "tesseract.error.file_not_found", "tesseract.hint.file_not_found", fields{"Path": provider.Display(notFound.Path)})
	}
	var perm *client.PermissionDeniedError
	if errors.As(err, &perm) {
		return provider.Fail(call, client.CodePermissionDenied, "tesseract.error.permission_denied", "tesseract.hint.permission_denied", fields{"Path": provider.Display(perm.Path)})
	}
	var invalid *client.InvalidImageError
	if errors.As(err, &invalid) {
		return provider.Fail(call, client.CodeInvalidImage, "tesseract.error.invalid_image", "tesseract.hint.invalid_image", fields{"Path": provider.Display(invalid.Path)})
	}
	var language *client.LanguageUnavailableError
	if errors.As(err, &language) {
		return provider.Fail(call, client.CodeLanguageUnavailable, "tesseract.error.language_unavailable", "tesseract.hint.language_unavailable", nil)
	}
	var empty *client.EmptyOutputError
	if errors.As(err, &empty) {
		return provider.Fail(call, client.CodeEmptyOutput, "tesseract.error.empty_output", "tesseract.hint.empty_output", fields{"Path": provider.Display(empty.Path)})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var conflict *client.OutputConflictError
	if errors.As(err, &conflict) {
		return provider.Fail(call, client.CodeOutputConflict, "tesseract.error.output_conflict", "tesseract.hint.output_conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		hint := "tesseract.hint.input"
		if usage.HintKey != "" {
			hint = "tesseract.hint." + usage.HintKey
		}
		if usage.MsgKey != "" {
			return provider.Fail(call, contract.UsageInvalid, "tesseract.error."+usage.MsgKey, hint, nil)
		}
		return provider.Fail(call, contract.UsageInvalid, "tesseract.error.usage", hint, fields{"Detail": i18n.OutsideError(usage.Outside)})
	}
	return provider.Fail(call, contract.Runtime, "tesseract.error.runtime", "tesseract.hint.runtime", nil)
}

// ocrRequest reads the flags of one OCR command. Only the text command declares lang and psm,
// so the other formats keep English and the default page mode.
func ocrRequest(call provider.Call, format client.Format) (client.OCRRequest, error) {
	lang := "eng"
	if v := call.Flags["ocr-lang"]; v != "" {
		lang = v
	}
	psm := 3
	if raw := call.Flags["psm"]; raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return client.OCRRequest{}, &client.UsageError{HintKey: "psm", MsgKey: "invalid_psm", Detail: "psm is not a number"}
		}
		psm = n
	}
	return client.OCRRequest{
		Input:  argAt(call.Args, 0),
		Output: argAt(call.Args, 1),
		Format: format,
		Lang:   lang,
		PSM:    psm,
		Force:  call.Flags["force"] == "true",
		DryRun: call.Flags["dry-run"] == "true",
	}, nil
}

func handleOCR(format client.Format) provider.Handler {
	return func(ctx context.Context, call provider.Call) contract.Outcome {
		req, err := ocrRequest(call, format)
		if err != nil {
			return mapError(call, err)
		}
		c := newClient()
		res, err := c.OCR(ctx, call, req)
		var overwrite *client.OverwriteRequiredError
		if errors.As(err, &overwrite) && !req.DryRun && !req.Force {
			confirmed, denied := provider.ConfirmOverwrite(ctx, call, req.Output)
			if !confirmed {
				return denied
			}
			req.Force = true
			res, err = c.OCR(ctx, call, req)
		}
		if err != nil {
			return mapError(call, err)
		}
		return ocrOutcome(call, format, res)
	}
}

func ocrOutcome(call provider.Call, format client.Format, res client.OCRResult) contract.Outcome {
	data := fields{"input": res.Input, "output": res.Output}
	if format == client.FormatText {
		data["lang"] = res.Lang
		data["psm"] = res.PSM
	}
	if res.DryRun {
		provider.PrintLine(call, call.Printer.T("tesseract.text.ocr_dry_run", fields{"Input": provider.Display(res.Input), "Output": provider.Display(res.Output)}))
		data["dry_run"] = true
		data["overwrite"] = res.Overwrite
		data["pending_checks"] = append(provider.PendingWrite(call.Printer, res.Overwrite),
			provider.PendingCheck{ID: "tesseract.run", Message: call.Printer.T("tesseract.pending.ocr")})
		return contract.Outcome{Data: data}
	}
	provider.PrintLine(call, call.Printer.T("tesseract.text.ocr_done", fields{
		"Input":  provider.Display(res.Input),
		"Output": provider.Display(res.Output),
		"Size":   call.Printer.Size(res.BytesWritten),
	}))
	data["bytes_written"] = res.BytesWritten
	return contract.Outcome{Data: data}
}

func handleLanguages(ctx context.Context, call provider.Call) contract.Outcome {
	res, err := newClient().Languages(ctx, call)
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("tesseract.text.languages", fields{
		"Total": len(res.Languages),
		"List":  joinLanguages(res.Languages),
	}))
	return contract.Outcome{Data: fields{"count": len(res.Languages), "languages": res.Languages}}
}

func joinLanguages(langs []string) string { return strings.Join(langs, ", ") }

func handleParameters(ctx context.Context, call provider.Call) contract.Outcome {
	n, err := newClient().Count(ctx, call, "--print-parameters", "Tesseract parameters:", true, 1)
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("tesseract.text.parameters", fields{"Total": n}))
	return contract.Outcome{Data: fields{"count": n}}
}

func handleFonts(ctx context.Context, call provider.Call) contract.Outcome {
	n, err := newClient().Count(ctx, call, "--print-fonts-table", "Tesseract fonts table:", false, 0)
	if err != nil {
		return mapError(call, err)
	}
	provider.PrintLine(call, call.Printer.T("tesseract.text.fonts", fields{"Total": n}))
	return contract.Outcome{Data: fields{"count": n}}
}
