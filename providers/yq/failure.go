package yq

import (
	"errors"

	"github.com/pascalandy/nicely/providers/yq/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// fail gives each typed error of the client its code and its texts.
func fail(call provider.Call, err error) contract.Outcome {
	answer := func(code contract.Code, id string, data fields) contract.Outcome {
		return provider.Fail(call, code, "yq.error."+id, "yq.hint."+id, data)
	}
	path := func(p string) fields { return fields{"Path": provider.DisplayPath(p)} }
	detail := func(d string) fields { return fields{"Detail": provider.Display(d)} }
	var (
		wrapped     *client.WrapOutcomeError
		missing     *client.FileNotFoundError
		denied      *client.PermissionDeniedError
		input       *client.InvalidInputError
		syntax      *client.InvalidExpressionError
		failed      *client.ExpressionFailedError
		unsupported *client.UnsupportedOutputError
		empty       *client.EmptyOutputError
		overwrite   *client.OverwriteRequiredError
		conflict    *client.OutputConflictError
		usage       *client.UsageError
	)
	switch {
	case errors.As(err, &wrapped):
		return wrapped.Outcome
	case errors.As(err, &missing):
		return answer(client.CodeFileNotFound, "file_not_found", path(missing.Path))
	case errors.As(err, &denied):
		return answer(client.CodePermissionDenied, "permission_denied", path(denied.Path))
	case errors.As(err, &input):
		data := path(input.Path)
		data["Detail"] = provider.Display(input.Detail)
		return answer(client.CodeInvalidInput, "invalid_input", data)
	case errors.As(err, &syntax):
		return answer(client.CodeInvalidExpression, "invalid_expression", detail(syntax.Detail))
	case errors.As(err, &failed):
		return answer(client.CodeExpressionFailed, "expression_failed", detail(failed.Detail))
	case errors.As(err, &unsupported):
		return answer(client.CodeUnsupportedOutput, "unsupported_output", detail(unsupported.Detail))
	case errors.As(err, &empty):
		return answer(client.CodeEmptyOutput, "empty_output", nil)
	case errors.As(err, &overwrite):
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", path(overwrite.Path))
	case errors.As(err, &conflict):
		return answer(client.CodeOutputConflict, "output_conflict", path(conflict.Path))
	case errors.As(err, &usage):
		return provider.Fail(call, contract.UsageInvalid, "yq.error.usage", "yq.hint."+usage.Hint, detail(usage.Detail))
	}
	return answer(contract.Runtime, "runtime", nil)
}
