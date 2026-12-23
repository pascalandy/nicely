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
	// intake.toml: missing-file on edit, levels, and subdump experiments.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Input file doesn't exist:") }, fileNotFoundErr},
	// intake.toml: stderr contract fact (Option/Input file missing).
	{func(s string) bool { return strings.HasPrefix(s, "Error! Option/Input file doesn't exist:") }, fileNotFoundErr},
	// intake.toml: text action bad font experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! --font: can't read the font") }, fileNotFoundErr},
	// intake.toml: invalid media on edit, levels, and subdump experiments.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Invalid media data:") }, invalidMediaErr},
	// intake.toml: whisper missing/invalid media experiment.
	{func(s string) bool { return s == "Error! Invalid media file" }, invalidMediaErr},
	// intake.toml: silent video all-cut preview and render experiments.
	{func(s string) bool { return s == "Error! Timeline is empty, nothing to do." }, func(s string) error { return &EmptyTimelineError{Reason: s} }},
	// intake.toml: whisper bad model experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Could not load whisper model:") }, func(s string) error { return &WhisperModelFailedError{Reason: s} }},
	// intake.toml: 4K render bad license file experiment.
	{func(s string) bool { return s == "Error! License key is in a bad format." }, func(s string) error { return &AuthRejectedError{Reason: s} }},
	// intake.toml: license expiration contract fact.
	{func(s string) bool {
		return s == "Error! License is expired." || strings.HasPrefix(s, "Error! This license is expired")
	}, func(s string) error { return &AuthRejectedError{Reason: s} }},
	// intake.toml: URL download failure experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Download file wasn't created:") }, func(s string) error { return &DownloadFailedError{Reason: s} }},
	// intake.toml: yt-dlp missing on PATH contract fact.
	{func(s string) bool { return strings.Contains(s, "yt-dlp` must be installed") }, func(s string) error { return &DownloadFailedError{Reason: s} }},
	// intake.toml: yt-dlp download error stderr.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR: ") }, func(s string) error { return &DownloadFailedError{Reason: s} }},
	// intake.toml: output equals input experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! The output would overwrite an input:") }, func(s string) error {
		return &UsageError{Name: "output", Reason: s, HintKey: "distinct_input_output"}
	}},
	// intake.toml: invalid container extension experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "Error! Extension: ") && strings.HasSuffix(s, " has no known formats")
	}, func(s string) error {
		return &UsageError{Name: "output", Reason: s, HintKey: "extension"}
	}},
	// intake.toml: invalid export format experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown export format:") }, usageWith("format", "export_format")},
	// intake.toml: invalid info container format experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown format:") }, usageWith("ext", "extension")},
	// intake.toml: invalid edit expression experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "Error! Unknown function:") || strings.HasPrefix(s, "Error! levels --edit:")
	}, usageWith("edit", "edit_expr")},
	// intake.toml: invalid action experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown action:") }, usageWith("", "usage")},
	// intake.toml: invalid display format on levels experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown display format:") }, usageWith("display", "display")},
	// intake.toml: invalid whisper format experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Invalid format:") }, usageWith("format", "whisper_format")},
	// intake.toml: invalid audio normalize experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown audio norm:") }, usageWith("audio-normalize", "audio_normalize")},
	// intake.toml: invalid video/audio codec experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Encoder not found:") }, usageWith("", "codec")},
	// intake.toml: invalid crf experiment.
	{func(s string) bool { return strings.Contains(s, "constant rate factor") }, usageWith("crf", "crf")},
	// intake.toml: invalid gop experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! invalid gop size:") }, usageWith("gop", "non_negative")},
	// intake.toml: invalid progress choice experiment.
	{func(s string) bool { return strings.Contains(s, " is not a choice for --progress") }, usageWith("progress", "progress")},
	// intake.toml: invalid video profile experiment.
	{func(s string) bool { return strings.Contains(s, " is not a valid profile for encoder:") }, usageWith("video-profile", "usage")},
	// intake.toml: invalid pixel format experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown pixel format:") }, usageWith("pix-fmt", "usage")},
	// intake.toml: invalid background color experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! Unknown color name:") }, usageWith("background", "usage")},
	// intake.toml: invalid export attribute experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "Error! Unknown parameter:") || strings.HasPrefix(s, "Error! --export: expected 'key=value'")
	}, usageWith("export-attr", "export_attr")},
	// intake.toml: invalid sample rate range, unit, or codec-disallowed sample rate experiments.
	{func(s string) bool {
		return strings.HasPrefix(s, "Error! Samplerate must be in range") ||
			strings.HasPrefix(s, "Error! Unknown unit:") ||
			(strings.HasPrefix(s, "Error! samplerate ") && strings.Contains(s, " not allowed for "))
	}, usageWith("sample-rate", "sample_rate")},
	// intake.toml: invalid marker color experiment.
	{func(s string) bool { return strings.HasPrefix(s, "Error! --marker color must be one of:") }, usageWith("marker", "marker")},
	// intake.toml: invalid audio layout experiment.
	{func(s string) bool { return s == "Error! Invalid layout" }, usageWith("audio-layout", "usage")},
	// intake.toml: invalid timebase, frame rate, number, resolution, transition, range, option experiments.
	{func(s string) bool {
		return strings.HasPrefix(s, "Error! Unknown option:") ||
			strings.HasPrefix(s, "Error! Invalid number:") ||
			strings.HasPrefix(s, "Error! Rational cannot be zero:") ||
			strings.HasPrefix(s, "Error! Rational cannot have a zero denominator:") ||
			strings.HasPrefix(s, "Error! Failed to rational:") ||
			strings.Contains(s, " needs argument, got option:") ||
			strings.Contains(s, " has too few arguments") ||
			strings.Contains(s, " takes two numbers") ||
			strings.Contains(s, " expects KIND:DURATION") ||
			strings.Contains(s, " only supports one input source") ||
			strings.HasPrefix(s, "Error! Invalid range:")
	}, usageWith("", "usage")},
}

func fileNotFoundErr(line string) error {
	return &FileNotFoundError{Reason: line}
}

func invalidMediaErr(line string) error {
	return &InvalidMediaError{Reason: line}
}

func usageWith(name, hintKey string) func(string) error {
	return func(line string) error {
		return &UsageError{Name: name, Reason: line, Outside: line, HintKey: hintKey}
	}
}

func mapExit(raw rawResult) ([]string, error) {
	lines := stderrLines(string(raw.stderr))
	warnings := extractWarnings(lines)
	if raw.exit == 0 {
		return warnings, nil
	}
	for _, pattern := range stderrPatterns {
		for _, line := range lines {
			if pattern.match(line) {
				return warnings, pattern.makeError(line)
			}
		}
	}
	return warnings, &RuntimeError{Reason: fmt.Sprintf("auto-editor exited with status %d", raw.exit)}
}

func stderrLines(text string) []string {
	var lines []string
	for rawLine := range strings.SplitSeq(text, "\n") {
		for segment := range strings.SplitSeq(rawLine, "\r") {
			if trimmed := strings.TrimSpace(segment); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
	}
	return lines
}

func extractWarnings(lines []string) []string {
	var warnings []string
	for _, line := range lines {
		if msg, ok := strings.CutPrefix(line, "Warning!"); ok {
			warnings = append(warnings, strings.TrimSpace(msg))
		}
	}
	return warnings
}
