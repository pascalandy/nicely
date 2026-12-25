package mupdftools

import (
	"errors"
	"strings"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
)

// failed turns each typed error of the client into the outcome that the manifest declares.
func failed(call provider.Call, err error) contract.Outcome {
	var outcome *client.OutcomeError
	if errors.As(err, &outcome) {
		return outcome.Outcome
	}
	var own *client.Error
	if errors.As(err, &own) {
		id := strings.ToLower(strings.TrimPrefix(string(own.Code), "MUPDFTOOLS_"))
		return provider.Fail(call, own.Code, "mupdftools.error."+id, "mupdftools.hint."+id, fields{"Subject": provider.Display(own.Subject)})
	}
	var occupied *client.OverwriteRequiredError
	if errors.As(err, &occupied) {
		return provider.Fail(call, contract.ConfirmationRequired, "confirm.required", "confirm.hint", fields{"Path": provider.Display(occupied.Path)})
	}
	var usage *client.UsageError
	if errors.As(err, &usage) {
		return provider.Fail(call, contract.UsageInvalid, "mupdftools.error.usage", "mupdftools.hint."+usage.Hint, fields{"Detail": i18n.Clip(usage.Detail)})
	}
	return provider.Fail(call, contract.Runtime, "mupdftools.error.runtime", "mupdftools.hint.runtime", nil)
}
