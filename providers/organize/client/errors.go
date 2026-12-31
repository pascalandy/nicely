package client

import (
	"bytes"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type errorPattern struct {
	verb   string
	needle []byte
	code   contract.Code
	msg    string
	hint   string
}

// errorPatterns maps known organize failures backed by intake.toml experiments.
// Unmatched non-zero exits fall through to RUNTIME (exit 1).
var errorPatterns = []errorPattern{
	// intake.toml experiment: "organize check invalid.yaml" -> "Error: Config problem" on stdout.
	{
		verb:   "check",
		needle: []byte("Error: Config problem"),
		code:   contract.UsageInvalid,
		msg:    "organize.invalid_config",
		hint:   "organize.hint_config",
	},
}

func mapError(call provider.Call, verb string, e wrap.Ended) contract.Outcome {
	for _, pat := range errorPatterns {
		if (pat.verb == "" || pat.verb == verb) && (bytes.Contains(e.Stdout, pat.needle) || bytes.Contains(e.Stderr, pat.needle)) {
			return provider.Fail(call, pat.code, pat.msg, pat.hint, nil)
		}
	}
	return e.Failed()
}

func invalidConfig(call provider.Call) *contract.Outcome {
	o := provider.Fail(call, contract.UsageInvalid, "organize.invalid_config", "organize.hint_config", nil)
	return &o
}

func invalidDirectory(call provider.Call) *contract.Outcome {
	o := provider.Fail(call, contract.UsageInvalid, "organize.invalid_directory", "organize.hint_directory", nil)
	return &o
}

func invalidTags(call provider.Call) *contract.Outcome {
	o := provider.Fail(call, contract.UsageInvalid, "organize.invalid_tags", "organize.hint_tags", nil)
	return &o
}

func failed(call provider.Call) *contract.Outcome {
	o := provider.Fail(call, contract.Runtime, "organize.runtime", "organize.retry", nil)
	return &o
}
