package client

import "strings"

type exitMode uint8

const (
	modeNormal exitMode = iota
	modeVerify
	modeDeviceEndpoints
)

type stderrRule struct {
	match      func(string) bool
	makeError  func(string) error
	verifyOnly bool
}

// stderrPatterns maps ffmpeg diagnostics to typed errors.
// Each rule cites its intake.toml experiment.
var stderrPatterns = []stderrRule{
	// intake.toml: missing-input and bad-output-dir experiments.
	{func(s string) bool {
		return s == "Error opening input files: No such file or directory" ||
			s == "Error opening output files: No such file or directory"
	}, func(s string) error { return &FileNotFoundError{Reason: s} }, false},
	// intake.toml: dir-input experiment.
	{func(s string) bool {
		return s == "Error opening input files: Is a directory"
	}, func(s string) error { return &UsageError{Name: "input", HintKey: "regular", Reason: s} }, false},
	// intake.toml: corrupt-input experiment.
	{func(s string) bool {
		return s == "Error opening input files: Invalid data found when processing input" ||
			(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "] Error opening input: Invalid data found when processing input"))
	}, func(s string) error { return &InvalidMediaError{Reason: s} }, false},
	// intake.toml: unknown-encoder and unknown-decoder experiments.
	{func(s string) bool {
		return s == "Error opening output files: Encoder not found" ||
			s == "Error opening input files: Decoder not found" ||
			strings.HasPrefix(s, "Unknown decoder '") ||
			(strings.HasPrefix(s, "[") && strings.Contains(s, "] Unknown encoder '"))
	}, func(s string) error { return &CodecNotFoundError{Reason: s} }, false},
	// intake.toml: unknown-filter and bad-filter-syntax experiments.
	{func(s string) bool {
		return s == "Error opening output files: Filter not found" ||
			(strings.HasPrefix(s, "[") && strings.Contains(s, "] No such filter: '")) ||
			(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "] Error initializing filters")) ||
			strings.HasPrefix(s, "Error configuring filter graph")
	}, func(s string) error { return &FilterInvalidError{Reason: s} }, false},
	// intake.toml: unknown-format and bad-output-ext experiments.
	{func(s string) bool {
		return (strings.HasPrefix(s, "[") && strings.Contains(s, "] Requested output format '")) ||
			strings.HasPrefix(s, "Unknown input format: '") ||
			(strings.HasPrefix(s, "[") && strings.Contains(s, "] Unable to choose an output format for '"))
	}, func(s string) error { return &FormatNotFoundError{Reason: s} }, false},
	// intake.toml: bad-stream-map and no-audio-extract experiments.
	{func(s string) bool {
		return (strings.HasPrefix(s, "Stream map '") && strings.HasSuffix(s, "' matches no streams.")) ||
			(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "] Output file does not contain any stream"))
	}, func(s string) error { return &StreamNotFoundError{Reason: s} }, false},
	// intake.toml: unsupported-muxer-codec experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "[") && strings.Contains(s, "] Could not write header (incorrect codec parameters ?)")
	}, func(s string) error { return &MuxIncompatibleError{Reason: s} }, false},
	// intake.toml: hwaccel-unavailable experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "Device creation failed:") ||
			(strings.HasPrefix(s, "[") && strings.Contains(s, "] Hardware device setup failed")) ||
			(strings.HasPrefix(s, "[") && strings.Contains(s, "] No device available for decoder:"))
	}, func(s string) error { return &HWAccelUnavailableError{Reason: s} }, false},
	// intake.toml: same-input-output-y experiment.
	{func(s string) bool {
		return s == "FFmpeg cannot edit existing files in-place."
	}, func(s string) error { return &UsageError{Name: "output", HintKey: "distinct_input_output", Reason: s} }, false},
	// intake.toml: fpsmax-r-conflict experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "[") && strings.HasSuffix(s, "] Only one of -fpsmax and -r can be set for a stream.")
	}, func(s string) error { return &UsageError{Name: "fps-max", HintKey: "rate_or_fps_max", Reason: s} }, false},
	// intake.toml: invalid-enc-time-base experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "[") && strings.Contains(s, "] Invalid time base: ")
	}, func(s string) error { return &UsageError{Name: "enc-time-base", HintKey: "time_base", Reason: s} }, false},
	// intake.toml: bad-timestamp experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "Invalid duration for option ")
	}, func(s string) error { return &UsageError{HintKey: "duration", Reason: s} }, false},
	// intake.toml: bad-pix-fmt experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "[") && strings.Contains(s, "] Unknown pixel format requested: ")
	}, func(s string) error { return &UsageError{Name: "pixel-format", HintKey: "pixel_format", Reason: s} }, false},
	// intake.toml: bad-sample-fmt experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "[") && strings.Contains(s, "] Invalid sample format '")
	}, func(s string) error { return &UsageError{Name: "sample-format", HintKey: "sample_format", Reason: s} }, false},
	// intake.toml: bad-channel-layout experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "[") && strings.Contains(s, "] Unknown channel layout: ")
	}, func(s string) error { return &UsageError{Name: "channel-layout", HintKey: "channel_layout", Reason: s} }, false},
	// intake.toml: unknown-option and option-placement experiments.
	{func(s string) bool {
		return strings.HasPrefix(s, "Unrecognized option '") ||
			strings.HasPrefix(s, "Failed to set value '") ||
			(strings.HasPrefix(s, "Option ") && strings.Contains(s, " cannot be applied to "))
	}, func(s string) error { return &UsageError{Reason: s} }, false},
	// intake.toml: sources-lavfi exit-lies experiment.
	{func(s string) bool {
		return strings.HasPrefix(s, "Cannot list sources:") ||
			strings.HasPrefix(s, "Cannot list sinks:")
	}, func(s string) error { return &DeviceUnsupportedError{Reason: s} }, false},
	// intake.toml: verify-null and max-error-rate experiments.
	{func(s string) bool {
		return (strings.HasPrefix(s, "[") && (strings.Contains(s, "corrupt decoded frame") ||
			strings.Contains(s, "Invalid data found"))) ||
			s == "Conversion failed!"
	}, func(s string) error { return &ErrorRateExceededError{Reason: s} }, true},
}

func matchDiagnostics(mode exitMode, lines []string) error {
	for _, rule := range stderrPatterns {
		if rule.verifyOnly && mode != modeVerify {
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
