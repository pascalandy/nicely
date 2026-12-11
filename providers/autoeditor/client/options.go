package client

import (
	"math"
	"slices"
	"strconv"
	"strings"
)

// ExportFormats maps single-file export mode names to their file extensions.
var ExportFormats = map[string]string{
	"premiere":      ".xml",
	"resolve":       ".fcpxml",
	"final-cut-pro": ".fcpxml",
	"shotcut":       ".mlt",
	"kdenlive":      ".kdenlive",
	"edl":           ".edl",
	"v1":            ".v1",
	"v2":            ".v2",
	"v3":            ".v3",
}

// ProgressChoices lists the valid --progress values documented by auto-editor.
var ProgressChoices = []string{"modern", "classic", "ascii", "machine", "none"}

// EditOpts holds editing, timeline, and diagnostic options shared across runs.
type EditOpts struct {
	Edit        string
	WhenNormal  string
	WhenSilent  string
	Margin      string
	IntroMargin string
	OutroMargin string
	Smooth      string
	Transition  string
	CutOut      []string
	AddIn       []string
	SetSpeed    []string
	SetAction   []string
	Marker      []string
	FrameRate   string
	SampleRate  string
	Resolution  string
	Background  string
	Progress    string
	Debug       bool
	Quiet       bool
	NoCache     bool
}

// RenderOpts holds container, video, and audio rendering flags.
type RenderOpts struct {
	NoVideo           bool
	NoAudio           bool
	NoSubtitles       bool
	NoData            bool
	Faststart         bool
	NoFaststart       bool
	Fragmented        bool
	NoFragmented      bool
	Chapters          bool
	NoChapters        bool
	VideoCodec        string
	VideoBitrate      string
	CRF               *int
	GOP               *int
	VideoProfile      string
	Preset            string
	PixFmt            string
	Scale             *float64
	Font              string
	NoSeek            bool
	NoPartialLossless bool
	AudioCodec        string
	AudioLayout       string
	AudioBitrate      string
	MixAudioStreams   bool
	AudioNormalize    string
}

// BuildEditArgs validates EditOpts and returns space-separated auto-editor args.
func BuildEditArgs(o EditOpts) ([]string, error) {
	if o.Progress != "" && !slices.Contains(ProgressChoices, o.Progress) {
		return nil, choiceError("progress", ProgressChoices...)
	}
	if o.FrameRate != "" {
		if err := validatePositiveRational("frame-rate", o.FrameRate); err != nil {
			return nil, err
		}
	}
	if o.SampleRate != "" {
		trimmed := strings.TrimSpace(o.SampleRate)
		if trimmed == "" || trimmed[0] == '-' || trimmed == "0" {
			return nil, &UsageError{Name: "sample-rate", HintKey: "positive", Reason: "sample-rate must be positive"}
		}
	}
	if o.Resolution != "" {
		if err := validateResolution(o.Resolution); err != nil {
			return nil, err
		}
	}
	if o.Transition != "" && strings.IndexByte(o.Transition, ':') <= 0 {
		return nil, &UsageError{Name: "transition", HintKey: "transition", Reason: "transition must use KIND:DURATION[:MIN-CUT]"}
	}
	for _, spec := range o.CutOut {
		if err := validateCommaCount("cut-out", spec, 2); err != nil {
			return nil, err
		}
	}
	for _, spec := range o.AddIn {
		if err := validateCommaCount("add-in", spec, 2); err != nil {
			return nil, err
		}
	}
	for _, spec := range o.SetSpeed {
		if err := validateCommaCount("set-speed", spec, 3); err != nil {
			return nil, err
		}
	}
	for _, spec := range o.SetAction {
		if err := validateMinCommas("set-action", spec, 2); err != nil {
			return nil, err
		}
	}
	for _, spec := range o.Marker {
		if strings.TrimSpace(spec) == "" {
			return nil, &UsageError{Name: "marker", HintKey: "marker", Reason: "marker must not be empty"}
		}
	}
	var args []string
	args = pairArg(args, "--edit", o.Edit)
	args = pairArg(args, "--when-normal", o.WhenNormal)
	args = pairArg(args, "--when-silent", o.WhenSilent)
	args = pairArg(args, "--margin", o.Margin)
	args = pairArg(args, "--intro-margin", o.IntroMargin)
	args = pairArg(args, "--outro-margin", o.OutroMargin)
	args = pairArg(args, "--smooth", o.Smooth)
	args = pairArg(args, "--transition", o.Transition)
	for _, spec := range o.CutOut {
		args = append(args, "--cut-out", spec)
	}
	for _, spec := range o.AddIn {
		args = append(args, "--add-in", spec)
	}
	for _, spec := range o.SetSpeed {
		args = append(args, "--set-speed", spec)
	}
	for _, spec := range o.SetAction {
		args = append(args, "--set-action", spec)
	}
	for _, spec := range o.Marker {
		args = append(args, "--marker", spec)
	}
	args = pairArg(args, "--frame-rate", o.FrameRate)
	args = pairArg(args, "--sample-rate", o.SampleRate)
	args = pairArg(args, "--resolution", o.Resolution)
	args = pairArg(args, "--background", o.Background)
	progress := o.Progress
	if progress == "" {
		progress = "none"
	}
	args = append(args, "--progress", progress)
	args = boolArg(args, "--debug", o.Debug)
	args = boolArg(args, "--quiet", o.Quiet)
	args = boolArg(args, "--no-cache", o.NoCache)
	args = append(args, "--no-open")
	return args, nil
}

// BuildRenderArgs validates RenderOpts and returns space-separated args.
func BuildRenderArgs(o RenderOpts) ([]string, error) {
	if o.Faststart && o.NoFaststart {
		return nil, &UsageError{Name: "faststart", HintKey: "mutually_exclusive", Reason: "faststart and no-faststart cannot both be set"}
	}
	if o.Fragmented && o.NoFragmented {
		return nil, &UsageError{Name: "fragmented", HintKey: "mutually_exclusive", Reason: "fragmented and no-fragmented cannot both be set"}
	}
	if o.Chapters && o.NoChapters {
		return nil, &UsageError{Name: "chapters", HintKey: "mutually_exclusive", Reason: "chapters and no-chapters cannot both be set"}
	}
	if o.CRF != nil && (*o.CRF < 0 || *o.CRF > 63) {
		return nil, &UsageError{Name: "crf", HintKey: "crf", Reason: "crf must be between 0 and 63"}
	}
	if o.GOP != nil && *o.GOP < 0 {
		return nil, &UsageError{Name: "gop", HintKey: "non_negative", Reason: "gop must be non-negative"}
	}
	if o.Scale != nil && (math.IsNaN(*o.Scale) || math.IsInf(*o.Scale, 0) || *o.Scale <= 0) {
		return nil, &UsageError{Name: "scale", HintKey: "positive", Reason: "scale must be greater than zero"}
	}
	if o.Font != "" {
		if err := ValidateInputFile(o.Font, "font"); err != nil {
			return nil, err
		}
	}
	if o.AudioNormalize != "" {
		if err := validateAudioNormalize(o.AudioNormalize); err != nil {
			return nil, err
		}
	}
	var args []string
	args = boolArg(args, "-vn", o.NoVideo)
	args = boolArg(args, "-an", o.NoAudio)
	args = boolArg(args, "-sn", o.NoSubtitles)
	args = boolArg(args, "-dn", o.NoData)
	args = boolArg(args, "--faststart", o.Faststart)
	args = boolArg(args, "--no-faststart", o.NoFaststart)
	args = boolArg(args, "--fragmented", o.Fragmented)
	args = boolArg(args, "--no-fragmented", o.NoFragmented)
	args = boolArg(args, "--chapters", o.Chapters)
	args = boolArg(args, "--no-chapters", o.NoChapters)
	args = pairArg(args, "--video-codec", o.VideoCodec)
	args = pairArg(args, "--video-bitrate", o.VideoBitrate)
	if o.CRF != nil {
		args = append(args, "-crf", strconv.Itoa(*o.CRF))
	}
	if o.GOP != nil {
		args = append(args, "--gop", strconv.Itoa(*o.GOP))
	}
	args = pairArg(args, "-profile:v", o.VideoProfile)
	args = pairArg(args, "--preset", o.Preset)
	args = pairArg(args, "--pix-fmt", o.PixFmt)
	if o.Scale != nil {
		args = append(args, "--scale", strconv.FormatFloat(*o.Scale, 'f', -1, 64))
	}
	args = pairArg(args, "--font", safeFileArg(o.Font))
	args = boolArg(args, "--no-seek", o.NoSeek)
	args = boolArg(args, "--no-partial-lossless", o.NoPartialLossless)
	args = pairArg(args, "--audio-codec", o.AudioCodec)
	args = pairArg(args, "--audio-layout", o.AudioLayout)
	args = pairArg(args, "--audio-bitrate", o.AudioBitrate)
	args = boolArg(args, "--mix-audio-streams", o.MixAudioStreams)
	args = pairArg(args, "--audio-normalize", o.AudioNormalize)
	return args, nil
}
