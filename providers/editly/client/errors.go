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

// stderrPatterns maps editly 0.14.2 stderr lines observed in intake.toml experiments.
var stderrPatterns = []struct {
	match     func(string) bool
	makeError func(string) error
}{
	// intake.toml experiment: env -u DISPLAY / DISPLAY=:99 editly ... (glTransitions.js:14).
	{
		func(s string) bool {
			return s == "Caught error Error: gl returned null, this probably means that some dependencies are not installed. See README."
		},
		func(s string) error { return &DisplayUnavailableError{Reason: s} },
	},
	// intake.toml experiment: editly --json remote.json5 (util.js:165).
	{
		func(s string) bool {
			return s == "Caught error AssertionError [ERR_ASSERTION]: Remote requests are not allowed"
		},
		func(s string) error { return &RemoteRequestsDeniedError{Reason: s} },
	},
	// intake.toml experiment: editly ... --transition-name not_a_real_transition (glTransitions.js:37).
	{
		func(s string) bool {
			return s == "Caught error TypeError: Cannot read properties of undefined (reading 'glsl')"
		},
		func(s string) error { return &InvalidTransitionError{Reason: s} },
	},
	// intake.toml experiment: editly --json notrname.json5 --out o.mp4 (transitions.js:41).
	{
		func(s string) bool {
			return s == "Caught error AssertionError [ERR_ASSERTION]: Please specify transition name or set duration to 0"
		},
		func(s string) error { return &InvalidTransitionError{Reason: s} },
	},
	// intake.toml experiment: editly --fast --out out_corrupt.mp4 fake.mp4 (cli.js:90).
	{
		func(s string) bool { return strings.HasPrefix(s, "Invalid file for clip ") },
		func(s string) error {
			return &InvalidClipError{Path: strings.TrimPrefix(s, "Invalid file for clip "), Reason: s, Outside: s}
		},
	},
	// intake.toml experiment: editly --fast --out o.mp4 sample.gz (cli.js:99).
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Caught error Error: Unrecognized clip or file type ")
		},
		func(s string) error { return &InvalidClipError{Reason: s, Outside: s} },
	},
	// intake.toml experiments: missing clip, missing JSON5, and missing font ENOENT.
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Caught error Error: ENOENT: no such file or directory, ")
		},
		func(s string) error { return &FileNotFoundError{Path: extractENOENTPath(s), Reason: s} },
	},
	// intake.toml experiment: editly --json missingfile.json5 --out o.mp4 (util.js:168).
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Caught error AssertionError [ERR_ASSERTION]: File does not exist ")
		},
		func(s string) error {
			const prefix = "Caught error AssertionError [ERR_ASSERTION]: File does not exist "
			return &FileNotFoundError{Path: strings.TrimPrefix(s, prefix), Reason: s}
		},
	},
	// intake.toml experiment: editly --json bad.json5.
	{
		func(s string) bool { return strings.HasPrefix(s, "Caught error SyntaxError: JSON5: ") },
		func(s string) error { return &InvalidSpecError{Reason: s, Outside: s} },
	},
	// intake.toml experiment: editly --json canvas.json5 --out out_canvas.mp4 (parseConfig.js:60).
	{
		func(s string) bool {
			return s == `Caught error AssertionError [ERR_ASSERTION]: "func" must be a function`
		},
		func(s string) error { return &InvalidSpecError{Reason: s, Outside: s, HintKey: "spec_func"} },
	},
	// intake.toml experiment: editly --json badlayer.json5 --out out_badlayer.mp4 (parseConfig.js:109).
	{
		func(s string) bool { return strings.HasPrefix(s, "Caught error Error: Invalid layer type ") },
		func(s string) error { return &InvalidSpecError{Reason: s, Outside: s} },
	},
	// intake.toml experiment: editly --json noclips.json5 (index.js:60).
	{
		func(s string) bool {
			return s == "Caught error TypeError: Cannot read properties of undefined (reading 'length')"
		},
		func(s string) error { return &InvalidSpecError{Reason: s, Outside: s} },
	},
	// intake.toml experiment: editly --json emptyclips.json5 --out o.mp4 (index.js:60).
	{
		func(s string) bool {
			return s == "Caught error AssertionError [ERR_ASSERTION]: Please provide at least 1 clip"
		},
		func(s string) error { return &InvalidSpecError{Reason: s, Outside: s} },
	},
	// intake.toml experiments: badclipobj, badlayerobj, notype, notext, badtrobj, badcut, badstart, nodur.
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
		func(s string) error { return &InvalidSpecError{Reason: s, Outside: s} },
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
	return &RuntimeError{
		Reason:     fmt.Sprintf("editly exited with status %d", raw.exit),
		DetailText: diagnosticLine(lines),
	}
}

func extractENOENTPath(line string) string {
	start := strings.IndexByte(line, '\'')
	if start < 0 || start+1 >= len(line) {
		return ""
	}
	end := strings.LastIndexByte(line, '\'')
	if end <= start+1 {
		return ""
	}
	return line[start+1 : end]
}

func diagnosticLine(lines []string) string {
	for _, line := range lines {
		if strings.HasPrefix(line, "Fontconfig ") || strings.HasPrefix(line, "WARNING: ") {
			continue
		}
		if strings.HasPrefix(line, "at ") {
			continue
		}
		return line
	}
	return ""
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
