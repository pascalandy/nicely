package client

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

var (
	// ValidVideoEncoders lists every encoder documented by HandBrakeCLI --help.
	ValidVideoEncoders = []string{
		"svt_av1", "svt_av1_10bit", "qsv_av1", "qsv_av1_10bit", "ffv1",
		"x264", "x264_10bit", "qsv_h264",
		"x265", "x265_10bit", "x265_12bit", "qsv_h265", "qsv_h265_10bit",
		"mpeg4", "mpeg2", "VP8", "VP9", "VP9_10bit",
		"dnxhr", "dnxhr_10bit", "ff_prores", "theora",
	}
	ValidFormats            = []string{"av_mp4", "av_mov", "av_mkv", "av_webm"}
	ValidRateModes          = []string{"vfr", "cfr", "pfr"}
	ValidHDRDynamicMetadata = []string{"hdr10plus", "dolbyvision", "all"}
	ValidHWDecoders         = []string{"nvdec", "qsv"}
	ValidAudioEncoders      = []string{
		"av_aac", "copy:aac", "ac3", "copy:ac3", "eac3", "copy:eac3",
		"truehd", "copy:truehd", "copy:dts", "copy:dtshd", "copy:mp2",
		"mp3", "copy:mp3", "opus", "copy:opus", "vorbis", "copy:vorbis",
		"flac16", "flac24", "copy:flac", "alac16", "alac24", "copy:alac",
		"pcm16", "pcm24", "copy:pcm", "copy",
	}
	ValidCopyMask = []string{
		"aac", "ac3", "eac3", "truehd", "dts", "dtshd",
		"mp2", "mp3", "opus", "vorbis", "flac", "alac", "pcm",
	}
	ValidMixdowns = []string{
		"mono", "left_only", "right_only", "stereo",
		"dpl1", "dpl2", "5point1", "6point1", "7point1", "5_2_lfe",
	}
	ValidSampleRates = []string{
		"auto", "8", "11.025", "12", "16", "22.05", "24",
		"32", "44.1", "48", "88.2", "96", "176.4", "192",
	}
	ValidAudioDithers = []string{
		"auto", "none", "rectangular", "triangular", "triangular_hp", "lipshitz_ns",
	}
	ValidAutoNaming       = []string{"off", "unnamed", "all"}
	ValidCropModes        = []string{"auto", "conservative", "none", "custom"}
	ValidAnamorphicModes  = []string{"none", "auto", "loose", "custom"}
	ValidColorRanges      = []string{"auto", "limited", "full"}
	ValidColorMatrices    = []string{"2020", "709", "601", "ntsc", "pal"}
	ValidNLMeansTunes     = []string{"none", "film", "grain", "highmotion", "animation", "tape", "sprite"}
	ValidChromaTunes      = []string{"none", "tiny", "small", "medium", "wide", "verywide"}
	ValidUnsharpTunes     = []string{"none", "ultrafine", "fine", "medium", "coarse", "verycoarse"}
	ValidLapsharpTunes    = []string{"none", "film", "grain", "animation", "sprite"}
	ValidDeblockTunes     = []string{"small", "medium", "large"}
	ValidNormalizeEntries = []string{"0", "1"}
)

func ValidateChoice(field, value string, allowed []string) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return &UsageError{
		Name: field, HintKey: "choices",
		HintData: map[string]any{"Choices": allowed},
		Reason:   field + " value is not supported",
	}
}

func ValidateCommaChoices(field, value string, allowed []string) error {
	if strings.TrimSpace(value) == "" {
		return &UsageError{Name: field, HintKey: "required", Reason: field + " is empty"}
	}
	for part := range strings.SplitSeq(value, ",") {
		item := strings.TrimSpace(part)
		if !slices.Contains(allowed, item) {
			return &UsageError{
				Name: field, HintKey: "choices",
				HintData: map[string]any{"Choices": allowed},
				Reason:   field + " contains an unsupported value",
			}
		}
	}
	return nil
}

func ValidateRate(value string) error {
	v, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 1 || v > 1000 {
		return &UsageError{
			Name: "rate", HintKey: "range",
			HintData: map[string]any{"Min": "1", "Max": "1000"},
			Reason:   "rate must be between 1 and 1000",
		}
	}
	return nil
}

func ValidateDRC(value string) error {
	for part := range strings.SplitSeq(value, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 1.0 || v > 4.0 {
			return &UsageError{
				Name: "drc", HintKey: "range",
				HintData: map[string]any{"Min": "1.0", "Max": "4.0"},
				Reason:   "drc must be between 1.0 and 4.0",
			}
		}
	}
	return nil
}

func ValidateCommaFloats(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return &UsageError{Name: field, HintKey: "required", Reason: field + " is empty"}
	}
	for part := range strings.SplitSeq(value, ",") {
		v, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return &UsageError{Name: field, HintKey: "number", Reason: field + " must contain finite numbers"}
		}
	}
	return nil
}

func ValidatePreviews(value string) error {
	countStr, storeStr, ok := strings.Cut(value, ":")
	if !ok {
		return &UsageError{Name: "previews", HintKey: "previews", Reason: "previews must be count:0 or count:1"}
	}
	n, err := strconv.Atoi(countStr)
	if err != nil || n < 1 || (storeStr != "0" && storeStr != "1") {
		return &UsageError{Name: "previews", HintKey: "previews", Reason: "previews must be count:0 or count:1"}
	}
	return nil
}

func ValidateStartStop(field, value string) (string, error) {
	unit, numStr, ok := strings.Cut(value, ":")
	if !ok || (unit != "seconds" && unit != "frames" && unit != "pts") {
		return "", &UsageError{Name: field, HintKey: "time_offset", Reason: field + " must use seconds, frames, or pts"}
	}
	n, err := strconv.ParseInt(numStr, 10, 64)
	if err != nil || n < 0 {
		return "", &UsageError{Name: field, HintKey: "time_offset", Reason: field + " offset must be non-negative"}
	}
	return unit, nil
}

func ValidateCrop(value string) error {
	parts := strings.Split(value, ":")
	if len(parts) != 4 {
		return &UsageError{Name: "crop", HintKey: "crop", Reason: "crop must be top:bottom:left:right"}
	}
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return &UsageError{Name: "crop", HintKey: "crop", Reason: "crop values must be non-negative integers"}
		}
	}
	return nil
}

func ValidatePixelAspect(value string) error {
	xStr, yStr, ok := strings.Cut(value, ":")
	if !ok {
		return &UsageError{Name: "pixel-aspect", HintKey: "pixel_aspect", Reason: "pixel-aspect must be x:y"}
	}
	x, errX := strconv.Atoi(xStr)
	y, errY := strconv.Atoi(yStr)
	if errX != nil || errY != nil || x < 1 || y < 1 {
		return &UsageError{Name: "pixel-aspect", HintKey: "pixel_aspect", Reason: "pixel-aspect values must be positive"}
	}
	return nil
}

func ValidateChapters(value string) error {
	startStr, endStr, hasDash := strings.Cut(value, "-")
	start, err := strconv.Atoi(startStr)
	if err != nil || start < 1 {
		return &UsageError{Name: "chapters", HintKey: "chapters", Reason: "chapters must be N or N-M"}
	}
	if !hasDash {
		return nil
	}
	end, err := strconv.Atoi(endStr)
	if err != nil || end < start {
		return &UsageError{Name: "chapters", HintKey: "chapters", Reason: "chapters end must be >= start"}
	}
	return nil
}

// ValidateVerbose checks the bounded 0..2 HandBrakeCLI verbosity range.
func ValidateVerbose(v *int) error {
	if v != nil && (*v < 0 || *v > 2) {
		return &UsageError{
			Name: "handbrake-verbose", HintKey: "range",
			HintData: map[string]any{"Min": "0", "Max": "2"},
			Reason:   "handbrake-verbose must be between 0 and 2",
		}
	}
	return nil
}

// ValidatePresetName rejects empty or whitespace-only preset names.
func ValidatePresetName(name string) error {
	if strings.TrimSpace(name) == "" {
		return &UsageError{Name: "name", HintKey: "required", Reason: "preset name is required"}
	}
	return nil
}
