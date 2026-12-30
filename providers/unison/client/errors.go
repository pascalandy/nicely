package client

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const skippedPrefix = "  skipped: "

// summaryLineRE matches Unison's text-mode completion summary line.
// Source: intake.toml experiments 6 and 7.
var summaryLineRE = regexp.MustCompile(`^Synchronization complete at \d{2}:\d{2}:\d{2}  \((\d+) items? transferred, (\d+) skipped, (\d+) failed\)$`)

// stderrMarker pairs a text-mode stderr token with the exits it contradicts.
// Sources: providers/unison/sources/help.txt (Exit Code) and providers/unison/intake.toml.
type stderrMarker struct {
	token     string
	rejectOn0 bool
	rejectOn1 bool
	source    string
}

var stderrMarkers = []stderrMarker{
	{token: skippedPrefix, rejectOn0: true, rejectOn1: false, source: "intake.toml experiment 1 (stderr token); sources/help.txt Exit Code (exit 1)"},
	{token: "  failed: ", rejectOn0: true, rejectOn1: true, source: "intake.toml experiment 4 (stderr token); sources/help.txt Exit Code (exit 2)"},
	{token: "Synchronization incomplete", rejectOn0: true, rejectOn1: true, source: "intake.toml experiment 4 (stderr token); sources/help.txt Exit Code (exit 2)"},
	{token: "Error: ", rejectOn0: true, rejectOn1: true, source: "intake.toml experiment 5 (stderr token, exit 3); sources/help.txt Exit Code"},
}

func hasContradictoryLine(stderr string, exit int) bool {
	for line := range strings.SplitSeq(stderr, "\n") {
		line = strings.TrimSuffix(line, "\r")
		for _, m := range stderrMarkers {
			if (exit == 0 && m.rejectOn0 || exit == 1 && m.rejectOn1) && strings.HasPrefix(line, m.token) {
				return true
			}
		}
	}
	return false
}

// parseSkipped validates the exit-1 summary line and post-summary skipped lines,
// including multiline Unison diagnostics.
// Sources: intake.toml experiments 1, 6, 7, and 8.
func parseSkipped(stderr string) ([]string, bool) {
	var items []string
	expected := -1
	for line := range strings.SplitSeq(stderr, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := summaryLineRE.FindStringSubmatch(line); m != nil {
			if expected >= 0 {
				return nil, false
			}
			skipped, err1 := strconv.Atoi(m[2])
			failed, err2 := strconv.Atoi(m[3])
			if err1 != nil || err2 != nil || failed != 0 || skipped <= 0 {
				return nil, false
			}
			expected = skipped
			continue
		}
		if expected < 0 || line == "" {
			continue
		}
		if item, ok := strings.CutPrefix(line, skippedPrefix); ok {
			if len(items) > 0 && !strings.HasSuffix(items[len(items)-1], ")") {
				return nil, false
			}
			if item == "" || strings.Contains(item, "\r") || !strings.Contains(item, " (") {
				return nil, false
			}
			items = append(items, item)
			continue
		}
		if len(items) == 0 || strings.HasSuffix(items[len(items)-1], ")") || strings.Contains(line, "\r") {
			return nil, false
		}
		items[len(items)-1] += "\n" + line
	}
	if expected < 0 || len(items) != expected || (len(items) > 0 && !strings.HasSuffix(items[len(items)-1], ")")) {
		return nil, false
	}
	return items, true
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
func interpret(call provider.Call, e wrap.Ended, outputLimit int) ([]string, *contract.Outcome) {
	stderr := string(e.Stderr)
	var out contract.Outcome
	switch e.Exit {
	case 0:
		// intake.toml experiment 1: distinct files copied both ways with exit 0.
		if hasContradictoryLine(stderr, 0) {
			out = e.Malformed()
			return nil, &out
		}
		return []string{}, nil
	case 1:
		// sources/help.txt Exit Code and intake.toml experiments 1, 6, 7, and 8: 1 means skipped items with no failures.
		if len(e.Stderr) >= outputLimit || hasContradictoryLine(stderr, 1) {
			out = e.Malformed()
			return nil, &out
		}
		if items, ok := parseSkipped(stderr); ok {
			return items, nil
		}
		out = e.Malformed()
	case 2:
		// sources/help.txt Exit Code and intake.toml experiment 4: 2 means non-fatal transfer failures.
		out = provider.Fail(call, "UNISON_INCOMPLETE", "unison.partial", "unison.inspect", nil)
	default:
		// sources/help.txt Exit Code and intake.toml experiment 5: other exits map to RUNTIME.
		out = e.Failed()
	}
	return nil, &out
}
