package client

import (
	"fmt"
	"strings"
)

type exitMode uint8

const (
	modeRead exitMode = iota
	modeScan
	modeEncode
	modeQueue
)

type rawResult struct {
	exit   int
	stdout []byte
	stderr []byte
}

type stderrRule struct {
	match     func(string) bool
	makeError func(string) error
}

// stderrPatterns holds every HandBrakeCLI stderr failure rule in one table.
var stderrPatterns = []stderrRule{
	// intake.toml: unknown option exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "unknown option (") }, stderrUsage},
	// intake.toml: missing input exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "Missing input device.") }, stderrUsage},
	// intake.toml: missing output exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "Missing output file name.") }, stderrUsage},
	// intake.toml: incompatible --display-width and --pixel-aspect exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "Incompatible options:") }, func(s string) error { return &IncompatibleOptionsError{Reason: s} }},
	// intake.toml: WebM + x264 incompatible encoder/muxer exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: Incompatible ") }, func(s string) error { return &IncompatibleOptionsError{Reason: s} }},
	// intake.toml: invalid video encoder exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: Invalid video encoder (") }, func(s string) error { return &UsageError{Name: "encoder", Reason: s, HintKey: "encoder"} }},
	// intake.toml: invalid container exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: Invalid container (") }, func(s string) error { return &UsageError{Name: "format", Reason: s, HintKey: "format"} }},
	// intake.toml: invalid audio encoder exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: Invalid audio encoder (") }, func(s string) error { return &UsageError{Name: "aencoder", Reason: s, HintKey: "aencoder"} }},
	// intake.toml: unknown preset exits 2.
	{func(s string) bool { return strings.HasPrefix(s, "Invalid preset ") }, func(s string) error {
		name := strings.TrimSpace(strings.TrimPrefix(s, "Invalid preset "))
		return &InvalidPresetError{Preset: name, Reason: s}
	}},
	// intake.toml: missing or malformed preset import file exits 0 (exit-lies).
	{func(s string) bool { return strings.HasPrefix(s, "Preset import failed, file (") }, func(s string) error { return &PresetImportError{Reason: s} }},
	// intake.toml: missing GUI presets file exits 0 (exit-lies).
	{func(s string) bool { return strings.HasSuffix(s, "Failed to load GUI presets file") }, func(s string) error { return &PresetImportError{Reason: s} }},
	// intake.toml: missing or malformed queue file exits 2.
	{func(s string) bool { return strings.HasPrefix(s, "Error: Invalid queue file ") }, func(s string) error { return &InvalidQueueError{Reason: s} }},
	// intake.toml: missing SRT file exits 3.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: Could not open the SRT subtitle file ") }, func(s string) error { return &FileNotFoundError{Reason: s} }},
	// intake.toml: invalid chapter range exits 3.
	{func(s string) bool { return s == "ERROR: Invalid chapter start/end indexes" }, func(s string) error { return &UsageError{Name: "chapters", Reason: s, HintKey: "chapters"} }},
	// intake.toml: unavailable hardware device exits 3.
	{func(s string) bool { return s == "ERROR: hwaccel: failed to create hwdevice" }, func(s string) error { return &HardwareUnavailableError{Reason: s} }},
	// intake.toml: unwritable output path exits 3.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: avio_open2 failed") }, func(s string) error { return &EncodeFailedError{Reason: s} }},
	// intake.toml: encoder thread init failure (e.g. bad encoder preset) exits 3.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: Failure to initialise thread ") }, func(s string) error { return &EncodeFailedError{Reason: s} }},
	// intake.toml: missing or corrupt media source exits 2 with No title found.
	{func(s string) bool { return s == "No title found." }, func(s string) error { return &NoTitleError{Reason: s} }},
	// intake.toml: job initialization failure exits 0 (exit-lies).
	{func(s string) bool { return s == "Failed to initialize job" }, func(s string) error { return &EncodeFailedError{Reason: s} }},
	// intake.toml: runtime encode failure exits 3.
	{func(s string) bool { return strings.HasPrefix(s, "Encode failed (error ") }, func(s string) error { return &EncodeFailedError{Reason: s} }},
}

func stderrUsage(detail string) error {
	return &UsageError{Reason: detail, Outside: detail}
}

func textLines(raw []byte) []string {
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	parts := strings.Split(text, "\n")
	lines := make([]string, 0, len(parts))
	for _, line := range parts {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines
}

func mapExit(mode exitMode, raw rawResult) error {
	lines := textLines(raw.stderr)
	for _, rule := range stderrPatterns {
		for _, line := range lines {
			if rule.match(line) {
				return rule.makeError(line)
			}
		}
	}
	if raw.exit == 0 {
		// intake.toml: encode and queue runs must report Encode done! on stderr.
		if mode == modeEncode || mode == modeQueue {
			if !hasExactLine(lines, "Encode done!") {
				return &EncodeFailedError{Reason: "handbrake exited without finishing encode"}
			}
		}
		return nil
	}
	// intake.toml: exit 2 covers missing titles when no specific line matched.
	if raw.exit == 2 && (mode == modeScan || mode == modeEncode) {
		return &NoTitleError{Reason: "handbrake found no valid title"}
	}
	// intake.toml: exit 3 covers runtime encode failures.
	if raw.exit == 3 && (mode == modeEncode || mode == modeQueue) {
		return &EncodeFailedError{Reason: "handbrake encode failed with exit 3"}
	}
	// Every unmapped exit code maps to RUNTIME with exit 1.
	return &RuntimeError{Reason: fmt.Sprintf("handbrake exited with status %d", raw.exit)}
}

func hasExactLine(lines []string, want string) bool {
	return countExactLine(lines, want) > 0
}

func countExactLine(lines []string, want string) int {
	n := 0
	for _, line := range lines {
		if line == want {
			n++
		}
	}
	return n
}
