package client

import (
	"fmt"
	"math"
	"strconv"
)

func buildVideoAudioArgs(o EncodeOpts) ([]string, error) {
	var args []string
	if o.Encoder != "" {
		if err := ValidateChoice("encoder", o.Encoder, ValidVideoEncoders); err != nil {
			return nil, err
		}
		args = append(args, "--encoder", o.Encoder)
	}
	args = appendStrFlag(args, "--encoder-preset", o.EncoderPreset)
	if o.EncoderTune != "" {
		// intake.toml: --encoder-tune none fails libx264/libx265 initialization (exit 3).
		if o.EncoderTune == "none" {
			return nil, &UsageError{
				Name: "encoder-tune", HintKey: "encoder_tune_none",
				Reason: "omit --encoder-tune instead of passing none",
			}
		}
		args = append(args, "--encoder-tune", o.EncoderTune)
	}
	args = appendStrFlag(args, "--encoder-profile", o.EncoderProfile)
	args = appendStrFlag(args, "--encoder-level", o.EncoderLevel)
	args = appendStrFlag(args, "--encopts", o.EncOpts)
	if o.Quality != nil {
		if math.IsNaN(*o.Quality) || math.IsInf(*o.Quality, 0) {
			return nil, &UsageError{Name: "quality", HintKey: "number", Reason: "quality must be a finite number"}
		}
		args = append(args, "--quality", strconv.FormatFloat(*o.Quality, 'f', -1, 64))
	}
	if o.VB != nil {
		if *o.VB < 1 {
			return nil, &UsageError{Name: "vb", HintKey: "positive", Reason: "vb must be positive"}
		}
		args = append(args, "--vb", strconv.Itoa(*o.VB))
	}
	args = appendBoolFlag(args, o.MultiPass, "--multi-pass")
	args = appendBoolFlag(args, o.NoMultiPass, "--no-multi-pass")
	args = appendBoolFlag(args, o.Turbo, "--turbo")
	args = appendBoolFlag(args, o.NoTurbo, "--no-turbo")
	if o.Rate != "" {
		if err := ValidateRate(o.Rate); err != nil {
			return nil, err
		}
		args = append(args, "--rate", o.Rate)
	}
	if o.RateMode != "" {
		if err := ValidateChoice("rate-mode", o.RateMode, ValidRateModes); err != nil {
			return nil, err
		}
		args = append(args, "--"+o.RateMode)
	}
	if o.HDRDynamicMetadata != "" {
		if err := ValidateChoice("hdr-dynamic-metadata", o.HDRDynamicMetadata, ValidHDRDynamicMetadata); err != nil {
			return nil, err
		}
		args = append(args, "--hdr-dynamic-metadata", o.HDRDynamicMetadata)
	}
	args = appendBoolFlag(args, o.NoHDRDynamicMeta, "--no-hdr-dynamic-metadata")
	if o.EnableHWDecoding != "" {
		if err := ValidateChoice("enable-hw-decoding", o.EnableHWDecoding, ValidHWDecoders); err != nil {
			return nil, err
		}
		args = append(args, "--enable-hw-decoding", o.EnableHWDecoding)
	}
	args = appendBoolFlag(args, o.DisableHWDecoding, "--disable-hw-decoding")

	args = appendStrFlag(args, "--audio-lang-list", o.AudioLangList)
	args = appendBoolFlag(args, o.AllAudio, "--all-audio")
	args = appendBoolFlag(args, o.FirstAudio, "--first-audio")
	args = appendStrFlag(args, "--audio", o.Audio)
	if o.AEncoder != "" {
		if err := ValidateCommaChoices("aencoder", o.AEncoder, ValidAudioEncoders); err != nil {
			return nil, err
		}
		args = append(args, "--aencoder", o.AEncoder)
	}
	if o.AudioCopyMask != "" {
		if err := ValidateCommaChoices("audio-copy-mask", o.AudioCopyMask, ValidCopyMask); err != nil {
			return nil, err
		}
		args = append(args, "--audio-copy-mask", o.AudioCopyMask)
	}
	if o.AudioFallback != "" {
		if err := ValidateChoice("audio-fallback", o.AudioFallback, ValidAudioEncoders); err != nil {
			return nil, err
		}
		args = append(args, "--audio-fallback", o.AudioFallback)
	}
	args = appendStrFlag(args, "--ab", o.AB)
	if o.AQ != "" {
		if err := ValidateCommaFloats("aq", o.AQ); err != nil {
			return nil, err
		}
		args = append(args, "--aq", o.AQ)
	}
	if o.AC != "" {
		if err := ValidateCommaFloats("ac", o.AC); err != nil {
			return nil, err
		}
		args = append(args, "--ac", o.AC)
	}
	if o.Mixdown != "" {
		if err := ValidateCommaChoices("mixdown", o.Mixdown, ValidMixdowns); err != nil {
			return nil, err
		}
		args = append(args, "--mixdown", o.Mixdown)
	}
	if o.NormalizeMix != "" {
		if err := ValidateCommaChoices("normalize-mix", o.NormalizeMix, ValidNormalizeEntries); err != nil {
			return nil, err
		}
		args = append(args, "--normalize-mix", o.NormalizeMix)
	}
	if o.ARate != "" {
		if err := ValidateCommaChoices("arate", o.ARate, ValidSampleRates); err != nil {
			return nil, err
		}
		args = append(args, "--arate", o.ARate)
	}
	if o.DRC != "" {
		if err := ValidateDRC(o.DRC); err != nil {
			return nil, err
		}
		args = append(args, "--drc", o.DRC)
	}
	if o.Gain != "" {
		if err := ValidateCommaFloats("gain", o.Gain); err != nil {
			return nil, err
		}
		args = append(args, "--gain", o.Gain)
	}
	if o.ADither != "" {
		if err := ValidateCommaChoices("adither", o.ADither, ValidAudioDithers); err != nil {
			return nil, err
		}
		args = append(args, "--adither", o.ADither)
	}
	args = appendBoolFlag(args, o.KeepAName, "--keep-aname")
	args = appendBoolFlag(args, o.NoKeepAName, "--no-keep-aname")
	if o.AutoNamingBehavior != "" {
		if err := ValidateChoice("automatic-naming-behaviour", o.AutoNamingBehavior, ValidAutoNaming); err != nil {
			return nil, err
		}
		args = append(args, "--automatic-naming-behaviour", o.AutoNamingBehavior)
	}
	args = appendStrFlag(args, "--aname", o.AName)
	return args, nil
}

func buildPictureQSVArgs(o EncodeOpts) ([]string, error) {
	var args []string
	for _, spec := range []struct {
		name string
		flag string
		val  *int
	}{
		{"width", "--width", o.Width},
		{"height", "--height", o.Height},
		{"max-width", "--maxWidth", o.MaxWidth},
		{"max-height", "--maxHeight", o.MaxHeight},
		{"display-width", "--display-width", o.DisplayWidth},
		{"modulus", "--modulus", o.Modulus},
	} {
		if spec.val != nil {
			if *spec.val < 1 {
				return nil, &UsageError{Name: spec.name, HintKey: "positive", Reason: spec.name + " must be positive"}
			}
			args = append(args, spec.flag, strconv.Itoa(*spec.val))
		}
	}
	if o.CropMode != "" {
		if err := ValidateChoice("crop-mode", o.CropMode, ValidCropModes); err != nil {
			return nil, err
		}
		args = append(args, "--crop-mode", o.CropMode)
	}
	if o.Crop != "" {
		if err := ValidateCrop(o.Crop); err != nil {
			return nil, err
		}
		args = append(args, "--crop", o.Crop)
	}
	if o.CropThresholdPixels != nil {
		if *o.CropThresholdPixels < 0 {
			return nil, &UsageError{Name: "crop-threshold-pixels", HintKey: "non_negative", Reason: "must be zero or greater"}
		}
		args = append(args, "--crop-threshold-pixels", strconv.Itoa(*o.CropThresholdPixels))
	}
	if o.CropThresholdFrames != nil {
		if *o.CropThresholdFrames < 1 {
			return nil, &UsageError{Name: "crop-threshold-frames", HintKey: "positive", Reason: "must be at least 1"}
		}
		args = append(args, "--crop-threshold-frames", strconv.Itoa(*o.CropThresholdFrames))
	}
	if o.Anamorphic != "" {
		if err := ValidateChoice("anamorphic", o.Anamorphic, ValidAnamorphicModes); err != nil {
			return nil, err
		}
		if o.Anamorphic == "none" {
			args = append(args, "--non-anamorphic")
		} else {
			args = append(args, "--"+o.Anamorphic+"-anamorphic")
		}
	}
	if o.DisplayWidth != nil && o.PixelAspect != "" {
		return nil, &IncompatibleOptionsError{Reason: "display-width and pixel-aspect are mutually exclusive"}
	}
	args = appendBoolFlag(args, o.KeepDisplayAspect, "--keep-display-aspect")
	args = appendBoolFlag(args, o.NoKeepDisplayAspect, "--no-keep-display-aspect")
	if o.PixelAspect != "" {
		if err := ValidatePixelAspect(o.PixelAspect); err != nil {
			return nil, err
		}
		args = append(args, "--pixel-aspect", o.PixelAspect)
	}
	args = appendBoolFlag(args, o.ITUPAR, "--itu-par")
	args = appendBoolFlag(args, o.NoITUPAR, "--no-itu-par")
	if o.ColorRange != "" {
		if err := ValidateChoice("color-range", o.ColorRange, ValidColorRanges); err != nil {
			return nil, err
		}
		args = append(args, "--color-range", o.ColorRange)
	}
	if o.ColorMatrix != "" {
		if err := ValidateChoice("color-matrix", o.ColorMatrix, ValidColorMatrices); err != nil {
			return nil, err
		}
		args = append(args, "--color-matrix", o.ColorMatrix)
	}
	args = appendBoolFlag(args, o.EnableQSVDecoding, "--enable-qsv-decoding")
	args = appendBoolFlag(args, o.DisableQSVDecoding, "--disable-qsv-decoding")
	if o.QSVAsyncDepth != nil {
		if *o.QSVAsyncDepth < 0 {
			return nil, &UsageError{Name: "qsv-async-depth", HintKey: "non_negative", Reason: "must be zero or greater"}
		}
		args = append(args, fmt.Sprintf("--qsv-async-depth=%d", *o.QSVAsyncDepth))
	}
	if o.QSVAdapter != nil {
		if *o.QSVAdapter < 0 {
			return nil, &UsageError{Name: "qsv-adapter", HintKey: "non_negative", Reason: "must be zero or greater"}
		}
		args = append(args, fmt.Sprintf("--qsv-adapter=%d", *o.QSVAdapter))
	}
	return args, nil
}
