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

var stderrPatterns = []struct {
	match     func(string) bool
	makeError func(string) error
}{
	// intake.toml: invalid-language, lang-en-ZZ, and lang-sr-Latn-RS experiments.
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Error: Invalid value for '-l' / '--language':") ||
				(strings.HasPrefix(s, "ValueError:") && (strings.HasSuffix(s, "is not a valid language") ||
					strings.HasSuffix(s, "is not a valid country") ||
					strings.HasSuffix(s, "is not a valid script") ||
					strings.Contains(s, "Wrong IETF format.")))
		},
		func(s string) error { return &InvalidLanguageError{Reason: s, Outside: s} },
	},
	// intake.toml: invalid-encoding experiment (exit 1 Python traceback).
	{
		func(s string) bool { return strings.HasPrefix(s, "LookupError: unknown encoding:") },
		func(s string) error {
			enc := strings.TrimSpace(strings.TrimPrefix(s, "LookupError: unknown encoding:"))
			return &InvalidEncodingError{Encoding: enc, Reason: s, Outside: s}
		},
	},
	// intake.toml: missing-save-dir experiment (exit 1 FileNotFoundError).
	{
		func(s string) bool { return strings.HasPrefix(s, "FileNotFoundError:") },
		func(s string) error { return &DirectoryNotFoundError{Reason: s, Outside: s} },
	},
	// intake.toml: invalid-config-key and invalid-config-dir experiments (exit 2).
	{
		func(s string) bool { return strings.HasPrefix(s, "Error: Invalid value for '-c' / '--config':") },
		func(s string) error { return &ConfigInvalidError{Reason: s, Outside: s} },
	},
	// intake.toml: invalid-cache-dir-file and ro-cache-clear experiments (exit 2).
	{
		func(s string) bool { return strings.HasPrefix(s, "Error: Invalid value for '--cache-dir':") },
		func(s string) error { return &UsageError{Name: "cache-dir", HintKey: "cache_dir", Reason: s} },
	},
	// intake.toml: invalid-age experiment (exit 2).
	{
		func(s string) bool { return strings.HasPrefix(s, "Error: Invalid value for '-a' / '--age':") },
		func(s string) error { return &UsageError{Name: "age", HintKey: "age", Reason: s} },
	},
	// intake.toml: min-score-out-of-range experiment (exit 2).
	{
		func(s string) bool { return strings.HasPrefix(s, "Error: Invalid value for '-m' / '--min-score':") },
		func(s string) error { return &UsageError{Name: "min-score", HintKey: "min_score", Reason: s} },
	},
	// intake.toml: -w 0 and -w 51 experiments (exit 2).
	{
		func(s string) bool { return strings.HasPrefix(s, "Error: Invalid value for '-w' / '--max-workers':") },
		func(s string) error { return &UsageError{Name: "max-workers", HintKey: "max_workers", Reason: s} },
	},
	// intake.toml: -p bogus experiment (exit 2).
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Error: Invalid value for '-p' / '--provider':") ||
				strings.HasPrefix(s, "Error: Invalid value for '-pp' / '--extend-provider':") ||
				strings.HasPrefix(s, "Error: Invalid value for '-P' / '--ignore-provider':")
		},
		func(s string) error { return &UsageError{Name: "provider", HintKey: "provider", Reason: s} },
	},
	// intake.toml: -r bogus experiment (exit 2).
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Error: Invalid value for '-r' / '--refiner':") ||
				strings.HasPrefix(s, "Error: Invalid value for '-rr' / '--extend-refiner':") ||
				strings.HasPrefix(s, "Error: Invalid value for '-R' / '--ignore-refiner':")
		},
		func(s string) error { return &UsageError{Name: "refiner", HintKey: "refiner", Reason: s} },
	},
	// intake.toml: -n mixed static and -n 's/(/x/' experiments (exit 2).
	{
		func(s string) bool { return strings.HasPrefix(s, "Error: Invalid value for --name:") },
		func(s string) error { return &UsageError{Name: "name", HintKey: "name", Reason: s} },
	},
	// intake.toml: missing-language and unknown-subcommand experiments (exit 2).
	{
		func(s string) bool {
			return strings.HasPrefix(s, "Error: Missing option") ||
				strings.HasPrefix(s, "Error: No such command") ||
				strings.HasPrefix(s, "Error: No such option") ||
				strings.HasPrefix(s, "Error: Invalid value for ")
		},
		func(s string) error { return &UsageError{Reason: s, Outside: s} },
	},
}

func mapExit(raw rawResult) ([]string, error) {
	warnings := extractConfigWarnings(string(raw.stderr))
	if raw.exit == 0 {
		return warnings, nil
	}
	if err := matchStderrError(string(raw.stderr)); err != nil {
		return warnings, err
	}
	if lines := nonEmptyLines(string(raw.stderr)); len(lines) > 0 {
		return warnings, &RuntimeError{Reason: lines[len(lines)-1], Outside: lines[len(lines)-1]}
	}
	return warnings, &RuntimeError{MsgKey: "runtime_exit", ExitCode: raw.exit, Reason: fmt.Sprintf("subliminal exited with status %d", raw.exit)}
}

func matchStderrError(stderr string) error {
	lines := nonEmptyLines(stderr)
	for _, pattern := range stderrPatterns {
		for _, line := range lines {
			if pattern.match(line) {
				return pattern.makeError(line)
			}
		}
	}
	return nil
}

// extractConfigWarnings collects unused config entry warnings from stderr.
func extractConfigWarnings(stderr string) []string {
	// intake.toml: config-unused-provider-key experiment.
	const prefix = "Warning: Unused entries in the configuration file:"
	var warnings []string
	for _, line := range nonEmptyLines(stderr) {
		if strings.HasPrefix(line, prefix) {
			warnings = append(warnings, line)
		}
	}
	return warnings
}

func nonEmptyLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
