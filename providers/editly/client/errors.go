package client

import (
	"fmt"
	"strings"
)

type rawResult struct {
	exit   int
	stdout []byte
	stderr []byte
}

// stderrPatterns maps verified editly 0.14.2 diagnostics to typed errors.
var stderrPatterns = []struct {
	match     func(string) bool
	makeError func(string) error
}{
	// intake.toml: nodisp and bad_display experiments (glTransitions.js:14).
	{
		func(s string) bool {
			return s == "Caught error Error: gl returned null, this probably means that some dependencies are not installed. See README."
		},
		func(s string) error { return &DisplayUnavailableError{Reason: s} },
	},
	// intake.toml: remote_blocked experiment (util.js:165).
	{
		func(s string) bool {
			return s == "Caught error AssertionError [ERR_ASSERTION]: Remote requests are not allowed"
		},
		func(s string) error { return &RemoteRequestsDeniedError{Reason: s} },
	},
	// intake.toml: bad_transition experiment (glTransitions.js:37).
	{
		func(s string) bool {
			return s == "Caught error TypeError: Cannot read properties of undefined (reading 'glsl')"
		},
		func(s string) error { return &InvalidTransitionError{Reason: s} },
	},
	// intake.toml: transitions.js:41 missing transition name with nonzero duration.
	{
		func(s string) bool {
			return s == "Caught error AssertionError [ERR_ASSERTION]: Please specify transition name or set duration to 0"
		},
		func(s string) error { return &InvalidTransitionError{Reason: s} },
	},
	// intake.toml: corrupt_media experiment (cli.js:90).
	{
		func(s string) bool { return strings.HasPrefix(s, "Invalid file for clip ") },
		func(s string) error {
			return &InvalidClipError{Path: strings.TrimPrefix(s, "Invalid file for clip "), Reason: s}
		},
	},
	// intake.toml: cli.js:99 unrecognized MIME type for clip.
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Caught error Error: Unrecognized clip or file type ")
		},
		func(s string) error { return &InvalidClipError{Reason: s} },
	},
	// intake.toml: missing_clip, missing_json, and missing_font experiments.
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Caught error Error: ENOENT: no such file or directory, ")
		},
		func(s string) error { return &FileNotFoundError{Reason: s} },
	},
	// intake.toml: util.js:168 missing local file referenced by spec.
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Caught error AssertionError [ERR_ASSERTION]: File does not exist ")
		},
		func(s string) error { return &FileNotFoundError{Reason: s} },
	},
	// intake.toml: bad_json5 experiment.
	{
		func(s string) bool { return strings.HasPrefix(s, "Caught error SyntaxError: JSON5: ") },
		func(s string) error { return &InvalidSpecError{Reason: s} },
	},
	// intake.toml: canvas_json5 experiment (parseConfig.js:60).
	{
		func(s string) bool {
			return s == `Caught error AssertionError [ERR_ASSERTION]: "func" must be a function`
		},
		func(s string) error { return &InvalidSpecError{Reason: s, HintKey: "spec_func"} },
	},
	// intake.toml: bad_layer experiment (parseConfig.js:109).
	{
		func(s string) bool { return strings.HasPrefix(s, "Caught error Error: Invalid layer type ") },
		func(s string) error { return &InvalidSpecError{Reason: s} },
	},
	// intake.toml: noclips_json5 experiment (index.js:60).
	{
		func(s string) bool {
			return s == "Caught error TypeError: Cannot read properties of undefined (reading 'length')"
		},
		func(s string) error { return &InvalidSpecError{Reason: s} },
	},
	// intake.toml: index.js:60 empty clips array.
	{
		func(s string) bool {
			return s == "Caught error AssertionError [ERR_ASSERTION]: Please provide at least 1 clip"
		},
		func(s string) error { return &InvalidSpecError{Reason: s} },
	},
	// intake.toml: parseConfig.js:115, 121, 122, 95, 150, 179 and util.js:172.
	{
		func(s string) bool {
			return strings.HasPrefix(s, `Caught error AssertionError [ERR_ASSERTION]: "clips" must contain`) ||
				strings.HasPrefix(s, `Caught error AssertionError [ERR_ASSERTION]: "clip.layers" must contain`) ||
				s == `Caught error AssertionError [ERR_ASSERTION]: All "layers" must have a type` ||
				s == `Caught error AssertionError [ERR_ASSERTION]: Please specify a text` ||
				s == `Caught error AssertionError [ERR_ASSERTION]: Transition must be an object` ||
				s == `Caught error AssertionError [ERR_ASSERTION]: cutFrom must be lower than cutTo` ||
				strings.HasPrefix(s, `Caught error AssertionError [ERR_ASSERTION]: Invalid start `) ||
				strings.HasPrefix(s, `Caught error AssertionError [ERR_ASSERTION]: Duration parameter is required for videoless clip `)
		},
		func(s string) error { return &InvalidSpecError{Reason: s} },
	},
}

func mapExit(raw rawResult) error {
	if raw.exit == 0 {
		return nil
	}
	lines := textLines(string(raw.stderr))
	for _, pattern := range stderrPatterns {
		for _, line := range lines {
			if pattern.match(line) {
				return pattern.makeError(line)
			}
		}
	}
	// intake.toml: no_args and unknown_flag experiments exit 2 with meow help on stdout and empty stderr.
	if raw.exit == 2 && len(lines) == 0 && strings.Contains(string(raw.stdout), "Usage") {
		return &UsageError{Reason: "editly rejected the invocation arguments"}
	}
	return &RuntimeError{Reason: fmt.Sprintf("editly exited with status %d", raw.exit)}
}

func textLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
