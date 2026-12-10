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
	// intake.toml: unknown encoder experiments (--ovc=nosuchcodec, --oac=nosuchaudiocodec; also exit-lies on exit 0).
	{
		match: func(s string) bool {
			return strings.HasPrefix(s, "[encode] codec '") && strings.HasSuffix(s, "' not found.")
		},
		makeError: func(s string) error { return &CodecNotFoundError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: unknown container format experiment (--of=nosuchfmt).
	{
		match:     func(s string) bool { return s == "[encode] format not found" },
		makeError: func(s string) error { return &FormatNotFoundError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: unknown AVOption experiment (--ovcopts=badopt=1 / --oacopts=badopt=1; exit-lies on exit 0).
	{
		match: func(s string) bool {
			return (strings.HasPrefix(s, "[vo/lavc] AVOption '") || strings.HasPrefix(s, "[ao/lavc] AVOption '")) &&
				strings.HasSuffix(s, "' not found.")
		},
		makeError: func(s string) error { return &UsageError{Reason: s, HintKey: "avoption"} },
		onExit0:   true,
	},
	// intake.toml: unknown AVOption experiment (--ofopts=badopt=1; exit-lies on exit 0).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "[encode] Could not set AVOption ") },
		makeError: func(s string) error { return &UsageError{Reason: s, HintKey: "avoption"} },
		onExit0:   true,
	},
	// intake.toml: stream-record experiment (--stream-record=nodir/rec2.mkv; exit-lies on exit 0).
	{
		match:     func(s string) bool { return s == "[recorder] Failed opening output file." },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: hwdec/profile experiment (--hwdec=nosuchhwdec; exit-lies on exit 0).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Unsupported hwdec: ") },
		makeError: func(s string) error { return &UsageError{Name: "hwdec", Reason: s, HintKey: "hwdec"} },
		onExit0:   true,
	},
	// intake.toml: unsafe playlist experiment (--playlist=lavfi.m3u without --load-unsafe-playlists; exit-lies on exit 0).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "No protocol handler found to open URL ") },
		makeError: func(s string) error { return &InvalidMediaError{Reason: s} },
		onExit0:   true,
	},
	// intake.toml: missing-file experiment (missing.mp4).
	{
		match: func(s string) bool {
			return strings.HasPrefix(s, "[file] Cannot open file '") && strings.HasSuffix(s, ": No such file or directory")
		},
		makeError: func(s string) error { return &FileNotFoundError{Reason: s} },
	},
	// intake.toml: unrecognized media experiment (bad.txt).
	{
		match:     func(s string) bool { return s == "Failed to recognize file format." },
		makeError: func(s string) error { return &InvalidMediaError{Reason: s} },
	},
	// intake.toml: frame-extraction experiment (audio-only input with --no-audio exits 2).
	{
		match:     func(s string) bool { return s == "No video or audio streams selected." },
		makeError: func(s string) error { return &NoVideoError{Reason: s} },
		modes:     []exitMode{modeFrameExtract},
	},
	// intake.toml: audio-extraction experiment (video-only input with --no-video exits 2).
	{
		match:     func(s string) bool { return s == "No video or audio streams selected." },
		makeError: func(s string) error { return &NoAudioError{Reason: s} },
		modes:     []exitMode{modeAudioExtract},
	},
	// intake.toml: encode output failure experiment (--o=nodir/out.mkv).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "[encode] could not open '") },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: audio-extraction experiment (missing parent dir for --ao-pcm-file).
	{
		match: func(s string) bool {
			return strings.HasPrefix(s, "[ao/pcm] Failed to open ") && strings.HasSuffix(s, " for writing!")
		},
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: frame-extraction experiment (outdir is an existing regular file).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "[vo/image] Error creating output directory:") },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: stream-dump experiment (missing parent dir for --stream-dump).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Error opening dump file:") },
		makeError: func(s string) error { return &OutputFailedError{Reason: s} },
	},
	// intake.toml: hwdec/profile experiment (--profile=nosuchprofile).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Unknown profile '") },
		makeError: func(s string) error { return &UsageError{Name: "profile", Reason: s, HintKey: "profile"} },
	},
	// intake.toml: option-parsing experiment (--frames=-5).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Invalid value for option ") },
		makeError: func(s string) error { return &UsageError{Reason: s} },
	},
	// intake.toml: option-parsing, bad-filter, and rawvideo experiments (--start=notatime, --vf=nosuchfilter, --demuxer-rawvideo-mp-format=420p).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Option ") && strings.Contains(s, ": ") },
		makeError: func(s string) error { return &UsageError{Reason: s} },
	},
	// intake.toml: unknown-option and option-parsing experiments (--not-a-real-option, --speed=notanumber).
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Error parsing option ") },
		makeError: func(s string) error { return &UsageError{Reason: s} },
	},
	// intake.toml: unreadable-file and missing-file experiments (unreadable.mp4, missing.mp4) -- fallback open failure after specific patterns.
	{
		match:     func(s string) bool { return strings.HasPrefix(s, "Failed to open ") },
		makeError: func(s string) error { return &InvalidMediaError{Reason: s} },
	},
	// intake.toml: unsafe playlist experiment (--playlist=lavfi.m3u exiting 0 without opening a stream).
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
	// intake.toml: partial-playback experiment (sample.mp4 missing.mp4) and Exit codes fact (exit 3).
	if raw.exit == 3 {
		return &PartialPlaybackError{Reason: "some media inputs could not be played"}
	}
	if err := matchDiagnostics(mode, lines, false); err != nil {
		return err
	}
	// intake.toml: Exit codes fact and missing/unreadable/corrupt media experiments (exit 2).
	if raw.exit == 2 {
		return &InvalidMediaError{Reason: "mpv could not open or play the media input"}
	}
	// intake.toml: Exit codes fact -- every unmapped exit becomes RUNTIME with exit 1.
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
