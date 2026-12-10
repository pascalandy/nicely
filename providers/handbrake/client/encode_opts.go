package client

import (
	"fmt"
	"strconv"
	"strings"
)

// EncodeOpts holds typed flags shared by encode and preset export calls.
type EncodeOpts struct {
	Preset            string
	PresetImportFiles []string
	PresetImportGUI   bool
	NoDVDNav          bool
	Verbose           *int

	Title               *int
	MainFeature         bool
	MinDuration         *int
	MaxDuration         *int
	KeepDuplicateTitles bool
	Chapters            string
	Angle               *int
	Previews            string
	StartAtPreview      *int
	StartAt             string
	StopAt              string

	Format              string
	Markers             bool
	NoMarkers           bool
	Optimize            bool
	NoOptimize          bool
	IpodAtom            bool
	NoIpodAtom          bool
	AlignAV             bool
	KeepMetadata        bool
	NoMetadata          bool
	InlineParameterSets bool

	Encoder            string
	EncoderPreset      string
	EncoderTune        string
	EncoderProfile     string
	EncoderLevel       string
	EncOpts            string
	Quality            *float64
	VB                 *int
	MultiPass          bool
	NoMultiPass        bool
	Turbo              bool
	NoTurbo            bool
	Rate               string
	RateMode           string
	HDRDynamicMetadata string
	NoHDRDynamicMeta   bool
	EnableHWDecoding   string
	DisableHWDecoding  bool

	AudioLangList      string
	AllAudio           bool
	FirstAudio         bool
	Audio              string
	AEncoder           string
	AudioCopyMask      string
	AudioFallback      string
	AB                 string
	AQ                 string
	AC                 string
	Mixdown            string
	NormalizeMix       string
	ARate              string
	DRC                string
	Gain               string
	ADither            string
	KeepAName          bool
	NoKeepAName        bool
	AutoNamingBehavior string
	AName              string

	Width               *int
	Height              *int
	MaxWidth            *int
	MaxHeight           *int
	CropMode            string
	Crop                string
	CropThresholdPixels *int
	CropThresholdFrames *int
	Anamorphic          string
	DisplayWidth        *int
	KeepDisplayAspect   bool
	NoKeepDisplayAspect bool
	PixelAspect         string
	ITUPAR              bool
	NoITUPAR            bool
	Modulus             *int
	ColorRange          string
	ColorMatrix         string

	Filters   FilterOpts
	Subtitles SubtitleOpts

	EnableQSVDecoding  bool
	DisableQSVDecoding bool
	QSVAsyncDepth      *int
	QSVAdapter         *int
}

func BuildEncodeArgs(o EncodeOpts) ([]string, error) {
	var args []string
	for _, f := range o.PresetImportFiles {
		if err := ValidateRegularFile(f, "preset-import-file"); err != nil {
			return nil, err
		}
		args = append(args, "--preset-import-file", f)
	}
	if o.PresetImportGUI {
		args = append(args, "--preset-import-gui")
	}
	if o.Preset != "" {
		args = append(args, "--preset", o.Preset)
	}
	if o.NoDVDNav {
		args = append(args, "--no-dvdnav")
	}
	if o.Verbose != nil {
		if *o.Verbose < 0 || *o.Verbose > 2 {
			return nil, &UsageError{
				Name: "handbrake-verbose", HintKey: "range",
				HintData: map[string]any{"Min": "0", "Max": "2"},
				Reason:   "handbrake-verbose must be between 0 and 2",
			}
		}
		args = append(args, fmt.Sprintf("--verbose=%d", *o.Verbose))
	}
	for _, build := range []func() ([]string, error){
		func() ([]string, error) { return buildSourceDestArgs(o) },
		func() ([]string, error) { return buildVideoAudioArgs(o) },
		func() ([]string, error) { return buildPictureQSVArgs(o) },
		func() ([]string, error) { return buildFilterArgs(o.Filters) },
		func() ([]string, error) { return buildSubtitleArgs(o.Subtitles) },
	} {
		part, err := build()
		if err != nil {
			return nil, err
		}
		args = append(args, part...)
	}
	return args, nil
}

func buildSourceDestArgs(o EncodeOpts) ([]string, error) {
	var args []string
	if o.Title != nil {
		if *o.Title < 1 {
			return nil, &UsageError{Name: "title", HintKey: "positive", Reason: "title must be at least 1"}
		}
		args = append(args, "--title", strconv.Itoa(*o.Title))
	}
	if o.MainFeature {
		args = append(args, "--main-feature")
	}
	if o.MinDuration != nil {
		if *o.MinDuration < 0 {
			return nil, &UsageError{Name: "min-duration", HintKey: "non_negative", Reason: "min-duration must be zero or greater"}
		}
		args = append(args, "--min-duration", strconv.Itoa(*o.MinDuration))
	}
	if o.MaxDuration != nil {
		if *o.MaxDuration < 0 {
			return nil, &UsageError{Name: "max-duration", HintKey: "non_negative", Reason: "max-duration must be zero or greater"}
		}
		args = append(args, "--max-duration", strconv.Itoa(*o.MaxDuration))
	}
	if o.KeepDuplicateTitles {
		args = append(args, "--keep-duplicate-titles")
	}
	if o.Chapters != "" {
		if err := ValidateChapters(o.Chapters); err != nil {
			return nil, err
		}
		args = append(args, "--chapters", o.Chapters)
	}
	if o.Angle != nil {
		if *o.Angle < 1 {
			return nil, &UsageError{Name: "angle", HintKey: "positive", Reason: "angle must be at least 1"}
		}
		args = append(args, "--angle", strconv.Itoa(*o.Angle))
	}
	if o.Previews != "" {
		if err := ValidatePreviews(o.Previews); err != nil {
			return nil, err
		}
		args = append(args, "--previews", o.Previews)
	}
	if o.StartAtPreview != nil {
		if *o.StartAtPreview < 1 {
			return nil, &UsageError{Name: "start-at-preview", HintKey: "positive", Reason: "start-at-preview must be at least 1"}
		}
		args = append(args, "--start-at-preview", strconv.Itoa(*o.StartAtPreview))
	}
	var startUnit, stopUnit string
	var err error
	if o.StartAt != "" {
		if startUnit, err = ValidateStartStop("start-at", o.StartAt); err != nil {
			return nil, err
		}
		args = append(args, "--start-at", o.StartAt)
	}
	if o.StopAt != "" {
		if stopUnit, err = ValidateStartStop("stop-at", o.StopAt); err != nil {
			return nil, err
		}
		args = append(args, "--stop-at", o.StopAt)
	}
	if startUnit != "" && stopUnit != "" && startUnit != stopUnit {
		return nil, &UsageError{Name: "stop-at", HintKey: "time_unit_match", Reason: "start-at and stop-at units must match"}
	}
	if o.Format != "" {
		if err := ValidateChoice("format", o.Format, ValidFormats); err != nil {
			return nil, err
		}
		args = append(args, "--format", o.Format)
	}
	args = appendBoolFlag(args, o.Markers, "--markers")
	args = appendBoolFlag(args, o.NoMarkers, "--no-markers")
	args = appendBoolFlag(args, o.Optimize, "--optimize")
	args = appendBoolFlag(args, o.NoOptimize, "--no-optimize")
	args = appendBoolFlag(args, o.IpodAtom, "--ipod-atom")
	args = appendBoolFlag(args, o.NoIpodAtom, "--no-ipod-atom")
	args = appendBoolFlag(args, o.AlignAV, "--align-av")
	args = appendBoolFlag(args, o.KeepMetadata, "--keep-metadata")
	args = appendBoolFlag(args, o.NoMetadata, "--no-metadata")
	if o.IpodAtom && o.InlineParameterSets {
		return nil, &IncompatibleOptionsError{Reason: "ipod-atom and inline-parameter-sets cannot be combined"}
	}
	args = appendBoolFlag(args, o.InlineParameterSets, "--inline-parameter-sets")
	return args, nil
}

func appendBoolFlag(args []string, on bool, flag string) []string {
	if on {
		return append(args, flag)
	}
	return args
}

func appendStrFlag(args []string, flag, value string) []string {
	if value != "" {
		return append(args, flag, value)
	}
	return args
}

func appendOptionalArgFlag(args []string, flag, value string) []string {
	if value == "" {
		return args
	}
	if strings.TrimSpace(value) == "default" {
		return append(args, flag)
	}
	return append(args, flag+"="+value)
}
