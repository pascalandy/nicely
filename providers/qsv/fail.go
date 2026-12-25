package qsv

import (
	"errors"

	"github.com/pascalandy/nicely/providers/qsv/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func fail(call provider.Call, err error) contract.Outcome {
	answer := func(code contract.Code, id, detail string) contract.Outcome {
		return provider.Fail(call, code, "qsv.error."+id, "qsv.hint."+id, fields{"Detail": provider.Display(detail)})
	}
	var (
		wrapped   *client.WrapOutcomeError
		missing   *client.FileNotFoundError
		denied    *client.PermissionDeniedError
		input     *client.InvalidInputError
		request   *client.InvalidRequestError
		script    *client.ScriptFailedError
		network   *client.NetworkRefusedError
		uncached  *client.NotCachedError
		empty     *client.EmptyOutputError
		overwrite *client.OverwriteRequiredError
		remove    *client.DeleteRequiredError
		conflict  *client.OutputConflictError
		usage     *client.UsageError
		runtime   *client.RuntimeError
	)
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &missing):
		return answer(client.CodeFileNotFound, "file_not_found", missing.Path)
	case errors.As(err, &denied):
		return answer(client.CodePermissionDenied, "permission_denied", denied.Path)
	case errors.As(err, &input):
		return answer(client.CodeInvalidInput, "invalid_input", input.Detail)
	case errors.As(err, &request):
		return answer(client.CodeInvalidRequest, "invalid_request", request.Detail)
	case errors.As(err, &script):
		return answer(client.CodeScriptFailed, "script_failed", script.Detail)
	case errors.As(err, &network):
		return answer(client.CodeNetworkRefused, "network_refused", network.Detail)
	case errors.As(err, &uncached):
		return answer(client.CodeNotCached, "not_cached", uncached.Name)
	case errors.As(err, &empty):
		return answer(client.CodeEmptyOutput, "empty_output", "")
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(overwrite.Path)})
	case errors.As(err, &remove):
		return provider.Fail(call, contract.ConfirmationRequired, "qsv.error.delete", "qsv.hint.delete", fields{"Found": remove.Count})
	case errors.As(err, &conflict):
		return answer(client.CodeOutputConflict, "output_conflict", conflict.Path)
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "qsv.error.usage", "qsv.hint."+usage.Hint, fields{"Detail": provider.Display(usage.Detail)})
	case errors.As(err, &runtime):
		return answer(contract.Runtime, "runtime", runtime.Detail)
	}
	return answer(contract.Runtime, "runtime", "")
}
