package client

import (
	"slices"
	"strings"
)

// CommonOpts holds shared ffmpeg tuning flags across commands.
type CommonOpts struct {
	LogLevel                 string
	LogRepeat                bool
	LogLevelPrefix           bool
	Stats                    bool
	StatsPeriod              string
	Progress                 bool
	ReportFile               string
	Benchmark                bool
	BenchmarkAll             bool
	MaxAlloc                 *int64
	CPUFlags                 string
	CPUCount                 *int
	TimeLimit                *int
	IgnoreUnknown            bool
	CopyUnknown              bool
	RecastMedia              bool
	FindStreamInfo           *bool
	FilterThreads            *int
	FilterBufferedFrames     *int
	FilterComplexThreads     *int
	AutoConversionFilters    *bool
	ReinitFilter             *int
	DropChanged              *int
	Discard                  string
	CopyTS                   bool
	StartAtZero              bool
	CopyTB                   *int
	DTSDeltaThreshold        *float64
	DTSErrorThreshold        *float64
	FrameDropThreshold       *float64
	CopyInKF                 bool
	CopyPriorSS              *int
	TimeBase                 string
	EncTimeBase              string
	ThreadQueueSize          *int
	MuxDelay                 *float64
	MuxPreload               *float64
	MaxMuxingQueueSize       *int
	MuxingQueueDataThreshold *int64
	ReadRate                 *float64
	ReadRateInitialBurst     *float64
	ReadRateCatchup          *float64
	InitHWDevice             string
	FilterHWDevice           string
	HWAccel                  string
	HWAccelDevice            string
	HWAccelOutputFormat      string
	VAAPIDevice              string
	QSVDevice                string
	NoOverwrite              bool
}

var (
	validLogLevels        = []string{"error", "warning", "info", "verbose", "debug", "trace"}
	validInspectLogLevels = []string{"info", "verbose", "debug", "trace"}
	validDiscards         = []string{"none", "default", "noref", "bidir", "nokey", "nointra", "all"}
	validTargets          = []string{
		"vcd", "svcd", "dvd", "dv", "dv50",
		"pal-vcd", "pal-svcd", "pal-dvd", "pal-dv", "pal-dv50",
		"ntsc-vcd", "ntsc-svcd", "ntsc-dvd", "ntsc-dv", "ntsc-dv50",
		"film-vcd", "film-svcd", "film-dvd", "film-dv", "film-dv50",
	}
)

var (
	validFPSModes     = []string{"passthrough", "cfr", "vfr", "drop", "auto"}
	validPatternTypes = []string{"sequence", "glob", "none"}
)

type builtCommon struct {
	global []string
	input  []string
	output []string
	env    map[string]string
}

// ValidateCommonOpts validates shared tuning options before execution.
func ValidateCommonOpts(opts CommonOpts) error {
	_, err := buildCommonArgs(opts)
	return err
}

func validateCommonRanges(opts CommonOpts) error {
	if opts.LogLevel != "" && !slices.Contains(validLogLevels, opts.LogLevel) {
		return choiceError("log-level", validLogLevels)
	}
	if (opts.Benchmark || opts.BenchmarkAll) && opts.LogLevel != "" && !slices.Contains(validInspectLogLevels, opts.LogLevel) {
		return choiceError("log-level", validInspectLogLevels)
	}
	if opts.Discard != "" && !slices.Contains(validDiscards, opts.Discard) {
		return choiceError("discard", validDiscards)
	}
	if err := ValidatePositiveDuration(opts.StatsPeriod, "stats-period"); err != nil {
		return err
	}
	if opts.MaxAlloc != nil && *opts.MaxAlloc <= 0 {
		return positiveError("max-alloc")
	}
	if opts.CPUCount != nil && *opts.CPUCount < 0 {
		return nonNegativeError("cpu-count")
	}
	if opts.TimeLimit != nil && *opts.TimeLimit <= 0 {
		return positiveError("time-limit")
	}
	if opts.FilterThreads != nil && *opts.FilterThreads < 0 {
		return nonNegativeError("filter-threads")
	}
	if opts.FilterBufferedFrames != nil && *opts.FilterBufferedFrames < 0 {
		return nonNegativeError("filter-buffered-frames")
	}
	if opts.FilterComplexThreads != nil && *opts.FilterComplexThreads < 0 {
		return nonNegativeError("filter-complex-threads")
	}
	if opts.CopyTB != nil && (*opts.CopyTB < -1 || *opts.CopyTB > 1) {
		return &UsageError{Name: "copy-tb", HintKey: "copy_tb", Reason: "copy-tb must be -1, 0, or 1"}
	}
	if opts.ThreadQueueSize != nil && *opts.ThreadQueueSize <= 0 {
		return positiveError("thread-queue-size")
	}
	if opts.MaxMuxingQueueSize != nil && *opts.MaxMuxingQueueSize <= 0 {
		return positiveError("max-muxing-queue-size")
	}
	if opts.MuxingQueueDataThreshold != nil && *opts.MuxingQueueDataThreshold < 0 {
		return nonNegativeError("muxing-queue-data-threshold")
	}
	if opts.ReadRate != nil && *opts.ReadRate < 0 {
		return nonNegativeError("read-rate")
	}
	if opts.ReadRateInitialBurst != nil && *opts.ReadRateInitialBurst < 0 {
		return nonNegativeError("read-rate-initial-burst")
	}
	if opts.ReadRateCatchup != nil && *opts.ReadRateCatchup < 0 {
		return nonNegativeError("read-rate-catchup")
	}
	return nil
}

func choiceError(name string, allowed []string) *UsageError {
	return &UsageError{
		Name:     name,
		HintKey:  "choice",
		HintData: map[string]any{"Values": strings.Join(allowed, " ")},
		Reason:   "invalid value for " + name,
	}
}

func positiveError(name string) *UsageError {
	return &UsageError{Name: name, HintKey: "positive", Reason: name + " must be positive"}
}

func nonNegativeError(name string) *UsageError {
	return &UsageError{Name: name, HintKey: "non_negative", Reason: name + " must be non-negative"}
}

// ValidateTarget checks -target against documented ffmpeg values.
func ValidateTarget(target string) error {
	if target != "" && !slices.Contains(validTargets, target) {
		return choiceError("target", validTargets)
	}
	return nil
}

// ValidateFPSMode checks -fps_mode against documented ffmpeg values.
func ValidateFPSMode(mode string) error {
	if mode != "" && !slices.Contains(validFPSModes, mode) {
		return choiceError("fps-mode", validFPSModes)
	}
	return nil
}

// ValidateInspectLogLevel requires info or higher so ffmpeg prints stream headers.
func ValidateInspectLogLevel(level string) error {
	if level != "" && !slices.Contains(validInspectLogLevels, level) {
		return choiceError("log-level", validInspectLogLevels)
	}
	return nil
}

// ValidatePatternType checks image2 -pattern_type against documented values.
func ValidatePatternType(patternType string) error {
	if patternType != "" && !slices.Contains(validPatternTypes, patternType) {
		return choiceError("pattern-type", validPatternTypes)
	}
	return nil
}
