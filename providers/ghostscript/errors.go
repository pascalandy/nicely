package ghostscript

import (
	"errors"

	"github.com/pascalandy/nicely/providers/ghostscript/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// mapError turns each typed error of the client into the outcome that the manifest declares.
func mapError(call provider.Call, err error) contract.Outcome {
	var wrapped *client.WrapOutcomeError
	if errors.As(err, &wrapped) {
		return wrapped.Outcome
	}
	var notFound *client.FileNotFoundError
	if errors.As(err, &notFound) {
		return provider.Fail(call, client.CodeFileNotFound, "ghostscript.error.file_not_found", "ghostscript.hint.file_not_found", fields{"Path": provider.Display(notFound.Path)})
	}
	var perm *client.PermissionDeniedError
	if errors.As(err, &perm) {
		return provider.Fail(call, client.CodePermissionDenied, "ghostscript.error.permission_denied", "ghostscript.hint.permission_denied", fields{"Path": provider.Display(perm.Path)})
	}
	var invalid *client.InputInvalidError
	if errors.As(err, &invalid) {
		return provider.Fail(call, client.CodeInputInvalid, "ghostscript.error.input_invalid", "ghostscript.hint.input_invalid", fields{"Path": provider.Display(invalid.Path)})
	}
	var pageErr *client.PageOutOfRangeError
	if errors.As(err, &pageErr) {
		return provider.Fail(call, client.CodePageOutOfRange, "ghostscript.error.page_out_of_range", "ghostscript.hint.page_out_of_range", fields{"Path": provider.Display(pageErr.Path), "Page": pageErr.Page})
	}
	var unwritable *client.OutputUnwritableError
	if errors.As(err, &unwritable) {
		return provider.Fail(call, client.CodeOutputUnwritable, "ghostscript.error.output_unwritable", "ghostscript.hint.output_unwritable", fields{"Path": provider.Display(unwritable.Path)})
	}
	var outInvalid *client.OutputInvalidError
	if errors.As(err, &outInvalid) {
		return provider.Fail(call, client.CodeOutputInvalid, "ghostscript.error.output_invalid", "ghostscript.hint.output_invalid", fields{"Path": provider.Display(outInvalid.Path)})
	}
	var empty *client.EmptyOutputError
	if errors.As(err, &empty) {
		return provider.Fail(call, client.CodeEmptyOutput, "ghostscript.error.empty_output", "ghostscript.hint.empty_output", fields{"Path": provider.Display(empty.Path)})
	}
	var overwrite *client.OverwriteRequiredError
	if errors.As(err, &overwrite) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	}
	var conflict *client.OutputConflictError
	if errors.As(err, &conflict) {
		return provider.Fail(call, client.CodeOutputConflict, "ghostscript.error.output_conflict", "ghostscript.hint.output_conflict", fields{"Path": provider.Display(conflict.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		hint := "ghostscript.hint.input"
		if usage.HintKey != "" {
			hint = "ghostscript.hint." + usage.HintKey
		}
		if usage.MsgKey != "" {
			data := fields{}
			if usage.Flag != "" {
				data["Flag"] = "--" + usage.Flag
			}
			if usage.Value != "" {
				data["Value"] = provider.Display(usage.Value)
			}
			return provider.Fail(call, contract.UsageInvalid, "ghostscript.error."+usage.MsgKey, hint, data)
		}
		return provider.Fail(call, contract.UsageInvalid, "ghostscript.error.usage", hint, fields{"Detail": i18n.OutsideError(usage.Outside)})
	}
	return provider.Fail(call, contract.Runtime, "ghostscript.error.runtime", "ghostscript.hint.runtime", nil)
}
