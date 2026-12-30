package client

import (
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const skippedPrefix = "  skipped: "

// stderrMarker pairs a text-mode stderr token with the exits it contradicts.
// Sources: providers/unison/sources/help.txt (Exit Code) and providers/unison/intake.toml.
type stderrMarker struct {
	token     string
	rejectOn0 bool
	rejectOn1 bool
	source    string
}

var stderrMarkers = []stderrMarker{
	{token: skippedPrefix, rejectOn0: true, rejectOn1: false, source: "intake.toml experiment 1 (exit 1 skipped conflict)"},
	{token: "  failed: ", rejectOn0: true, rejectOn1: true, source: "sources/help.txt Exit Code (exit 2 transfer failure)"},
	{token: "Fatal error:", rejectOn0: true, rejectOn1: true, source: "sources/help.txt Exit Code (exit 3 fatal failure)"},
	{token: "Synchronization incomplete", rejectOn0: true, rejectOn1: true, source: "sources/help.txt Exit Code (exit 2 partial failure)"},
}

func invalidInput(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, "UNISON_INVALID_INPUT", "unison.invalid", "unison.hint", nil)
	return &out
}

func stateFailure(call provider.Call) *contract.Outcome {
	out := provider.Fail(call, contract.Runtime, "unison.state", "unison.state-hint", nil)
	return &out
}

// interpret maps text-mode Unison exits and stderr against sources/help.txt
// (Exit Code) and intake.toml. Any contradictory stderr or unknown exit maps
// to RUNTIME with exit 1.
func interpret(call provider.Call, e wrap.Ended) ([]string, *contract.Outcome) {
	stderr := string(e.Stderr)
	var out contract.Outcome
	switch e.Exit {
	case 0:
		// sources/help.txt Exit Code: 0 means complete transfer with no skips or failures.
		for _, m := range stderrMarkers {
			if m.rejectOn0 && strings.Contains(stderr, m.token) {
				out = e.Malformed()
				return nil, &out
			}
		}
		return []string{}, nil
	case 1:
		// sources/help.txt Exit Code and intake.toml: 1 means skipped items and no failures.
		for _, m := range stderrMarkers {
			if m.rejectOn1 && strings.Contains(stderr, m.token) {
				out = e.Malformed()
				return nil, &out
			}
		}
		items := []string{}
		for line := range strings.SplitSeq(stderr, "\n") {
			line = strings.TrimSuffix(line, "\r")
			if item, ok := strings.CutPrefix(line, skippedPrefix); ok && item != "" {
				items = append(items, item)
			}
		}
		if len(items) > 0 {
			return items, nil
		}
		out = e.Malformed()
	case 2:
		// sources/help.txt Exit Code: 2 means non-fatal transfer failures.
		out = provider.Fail(call, "UNISON_INCOMPLETE", "unison.partial", "unison.inspect", nil)
	default:
		// sources/help.txt Exit Code and intake.toml fact 2: other exits map to RUNTIME.
		out = e.Failed()
	}
	return nil, &out
}
