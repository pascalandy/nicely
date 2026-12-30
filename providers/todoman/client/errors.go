package client

import (
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type stderrRule struct {
	pattern string
	code    contract.Code
	msg     string
	hint    string
}

// stderrRules maps known initial-read stderr patterns to contract error codes.
// Evidence: providers/todoman/intake.toml (sourced fact and malformed .ics experiment on todo 4.7.0).
var stderrRules = []stderrRule{
	{
		pattern: "Failed to read entry ",
		code:    contract.UsageInvalid,
		msg:     "todoman.bad",
		hint:    "todoman.fix",
	},
}

func mapStderr(call provider.Call, end wrap.Ended, preparing bool) contract.Outcome {
	if preparing && len(end.Stderr) > 0 {
		text := string(end.Stderr)
		for _, rule := range stderrRules {
			if strings.Contains(text, rule.pattern) {
				return provider.Fail(call, rule.code, rule.msg, rule.hint, nil)
			}
		}
	}
	return end.Failed()
}
