package client

import (
	"fmt"
	"slices"
	"strings"
)

type exitMode uint8

const (
	modePlay exitMode = iota
	modeEncode
	modeFrameExtract
	modeAudioExtract
	modeStreamDump
	modeStreamRecord
	modeList
	modeStats
)

type rawResult struct {
	exit   int
	stdout []byte
	stderr []byte
}

type diagnosticRule struct {
	match     func(string) bool
	makeError func(string) error
	modes     []exitMode
	onExit0   bool
}

// diagnosticPatterns maps mpv stdout and stderr lines to typed errors.
// Each row cites its intake.toml fact or experiment.
var diagnosticPatterns = []diagnosticRule{
	// intake.toml: D03, D16a, C12 -- unknown video or audio encoder (also exit-lies on exit 0).
	{
		match: func(s string) bool {
			return strings.HasPrefix(s, "[encode] codec '") && strings.HasSuffix(s, "' not found.")
		},
		makeError: func(s string) error { return &CodecNotFoundError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: D04 -- unknown container format.
	{
		match:     func(s string) bool { return s == "[encode] format not found" },
		makeError: func(s string) error { return &FormatNotFoundError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: D16b, D16c -- unknown codec AVOption (exit-lies on exit 0).
	{
		match: func(s string) bool {
			return (strings.HasPrefix(s, "[vo/lavc] AVOption '") || strings.HasPrefix(s, "[ao/lavc] AVOption '")) &&
				strings.HasSuffix(s, "' not found.")
		},
		makeError: func(s string) error { return &UsageError{Reason: s, HintKey: "avoption"} },
		onExit0:   true,
	},
	// intake.toml: D16d -- unknown format AVOption (exit-lies on exit 0).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "[encode] Could not set AVOption ") },
		makeError: func(s string) error { return &UsageError{Reason: s, HintKey: "avoption"} },
		onExit0:   true,
	},
	// intake.toml: D09b -- stream-record output open failure (exit-lies on exit 0).
	{
		match:     func(s string) bool { return s == "[recorder] Failed opening output file." },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: T8 -- unsupported hardware decoder (exit-lies on exit 0).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Unsupported hwdec: ") },
		makeError: func(s string) error { return &UsageError{Name: "hwdec", Reason: s, HintKey: "hwdec"} },
		onExit0:   true,
	},
	// intake.toml: U01 -- unsafe playlist protocol blocked (exit-lies on exit 0).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "No protocol handler found to open URL ") },
		makeError: func(s string) error { return &InvalidMediaError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: D01 -- missing input file.
	{
		match: func(s string) bool {
			return strings.HasPrefix(s, "[file] Cannot open file '") && strings.HasSuffix(s, ": No such file or directory")
		},
		makeError: func(s string) error { return &FileNotFoundError{Reason: s} },
	},
	// intake.toml: D02 -- unrecognized or corrupt media file.
	{
		match:     func(s string) bool { return s == "Failed to recognize file format." },
		makeError: func(s string) error { return &InvalidMediaError{Reason: s} },
	},
	// intake.toml: E17b -- frame extract on audio-only input with --no-audio prints missing streams and exits 2.
	{
		match:     func(s string) bool { return s == "No video or audio streams selected." },
		makeError: func(s string) error { return &NoVideoError{Reason: s} },
		modes:     []exitMode{modeFrameExtract},
	},
	// intake.toml: E19b -- audio extract on video-only input with --no-video prints missing streams and exits 2.
	{
		match:     func(s string) bool { return s == "No video or audio streams selected." },
		makeError: func(s string) error { return &NoAudioError{Reason: s} },
		modes:     []exitMode{modeAudioExtract},
	},
	// intake.toml: D05 -- encoding output file could not be opened.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "[encode] could not open '") },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: C04 -- PCM output file could not be opened.
	{
		match: func(s string) bool {
			return strings.HasPrefix(s, "[ao/pcm] Failed to open ") && strings.HasSuffix(s, " for writing!")
		},
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: C03 -- image output directory creation failed.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "[vo/image] Error creating output directory:") },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: D13 -- stream dump output file could not be opened.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Error opening dump file:") },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: T8 -- unknown profile name.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Unknown profile '") },
		makeError: func(s string) error { return &UsageError{Name: "profile", Reason: s, HintKey: "profile"} },
	},
	// intake.toml: E05, T8 -- invalid option value.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Invalid value for option ") },
		makeError: func(s string) error { return &UsageError{Reason: s} },
	},
	// intake.toml: D06, D11, T8 -- option parameter rejected by mpv.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Option ") && strings.Contains(s, ": ") },
		makeError: func(s string) error { return &UsageError{Reason: s} },
	},
	// intake.toml: E03, E04, E05 -- generic option parse error.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Error parsing option ") },
		makeError: func(s string) error { return &UsageError{Reason: s} },
	},
	// intake.toml: U01 -- playlist load error exiting 0 without opening a stream.
	{
		match:     func(s string) bool { return s == "Exiting... (Errors when loading file)" },
		makeError: func(s string) error { return &InvalidMediaError{Reason: s} },
		onExit0:   true,
	},
}

func mapExit(mode exitMode, raw rawResult) error {
	lines := diagnosticLines(raw.stdout, raw.stderr)
	if raw.exit == 0 {
		return matchDiagnostics(mode, lines, true)
	}
	// intake.toml: D14 -- exit 3 reports partial success across multiple files or playlist entries.
	if raw.exit == 3 {
		return &PartialPlaybackError{Reason: "some media inputs could not be played"}
	}
	if err := matchDiagnostics(mode, lines, false); err != nil {
		return err
	}
	// intake.toml: D01, D02 -- exit 2 reports an unplayable or unreadable media input.
	if raw.exit == 2 {
		return &InvalidMediaError{Reason: "mpv could not open or play the media input"}
	}
	// intake.toml: EXIT CODES -- every unmapped exit becomes RUNTIME with exit 1.
	return &RuntimeError{Reason: fmt.Sprintf("mpv exited with status %d", raw.exit)}
}

func matchDiagnostics(mode exitMode, lines []string, exit0Only bool) error {
	for _, rule := range diagnosticPatterns {
		if exit0Only && !rule.onExit0 {
			continue
		}
		if len(rule.modes) > 0 && !slices.Contains(rule.modes, mode) {
			continue
		}
		for _, line := range lines {
			if rule.match(line) {
				return rule.makeError(line)
			}
		}
	}
	return nil
}

func diagnosticLines(stdout, stderr []byte) []string {
	var lines []string
	for _, buf := range [][]byte{stderr, stdout} {
		for line := range strings.SplitSeq(string(buf), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
	}
	return lines
}
