package provider

import (
	"errors"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
)

// PublicationFailure reports a retained backup or competing writer while preserving the provider's conflict code.
func PublicationFailure(call Call, err error) (contract.Outcome, bool) {
	var recovery *platform.RecoveryError
	if errors.As(err, &recovery) {
		names := make([]string, len(recovery.Backups))
		for i, path := range recovery.Backups {
			names[i] = strconv.QuoteToGraphic(path)
		}
		return Fail(call, contract.Runtime, "provider.recovery_needed", "provider.recovery_hint", map[string]any{"Backups": strings.Join(names, ", ")}), true
	}
	if !errors.Is(err, platform.ErrOutputChanged) {
		return contract.Outcome{}, false
	}
	code := contract.Runtime
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		code = contract.Code(coded.Code())
	}
	return Fail(call, code, "provider.output_changed", "provider.output_changed_hint", nil), true
}
