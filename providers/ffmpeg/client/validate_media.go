package client

import "strings"

// Validate checks deterministic AudioExtractReq fields before dry-run or execution.
func (req AudioExtractReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.SampleRate != nil && *req.SampleRate <= 0 {
		return positiveError("sample-rate")
	}
	if req.Channels != nil && *req.Channels <= 0 {
		return positiveError("channels")
	}
	if err := ValidateFilterGraph(req.Filter, "filter"); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic AudioConvertReq fields before dry-run or execution.
func (req AudioConvertReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.SampleRate != nil && *req.SampleRate <= 0 {
		return positiveError("sample-rate")
	}
	if req.Channels != nil && *req.Channels <= 0 {
		return positiveError("channels")
	}
	if req.GuessLayoutMax != nil && *req.GuessLayoutMax < 0 {
		return nonNegativeError("guess-layout-max")
	}
	if req.ID3v2Version != nil && *req.ID3v2Version != 0 && *req.ID3v2Version != 3 && *req.ID3v2Version != 4 {
		return choiceError("id3v2-version", []string{"0", "3", "4"})
	}
	if err := ValidateFilterGraph(req.Filter, "filter"); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic AudioStripReq fields before dry-run or execution.
func (req AudioStripReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic VideoGIFReq fields before dry-run or execution.
func (req VideoGIFReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.FPS < 0 {
		return positiveError("fps")
	}
	if req.Width < 0 {
		return positiveError("width")
	}
	if err := ValidateDuration(req.Start, "start"); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}

// Validate checks deterministic VideoFramesReq fields before dry-run or execution.
func (req VideoFramesReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.Frames != nil && *req.Frames <= 0 {
		return positiveError("frames")
	}
	if err := ValidateFramePattern(req.Output, "output"); err != nil {
		return err
	}
	if err := ValidateFrameOutputFormat(req.Output); err != nil {
		return err
	}
	if err := ValidateScaleArgs(req.Scale, "scale"); err != nil {
		return err
	}
	if err := ValidateDuration(req.Start, "start"); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}

// Validate checks deterministic VideoFromImagesReq fields before dry-run or execution.
func (req VideoFromImagesReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if err := ValidatePatternType(req.PatternType); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic VideoScaleReq fields before dry-run or execution.
func (req VideoScaleReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if err := ValidateFPSMode(req.FPSMode); err != nil {
		return err
	}
	if req.Rate != "" && req.FPSMax != "" {
		return &UsageError{Name: "fps-max", HintKey: "rate_or_fps_max", Reason: "ffmpeg cannot set both -r and -fpsmax on one stream"}
	}
	if err := ValidateFilterGraph(req.Filter, "filter"); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic VideoTwoPassReq fields before dry-run or execution.
func (req VideoTwoPassReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.VideoBitrate == "" {
		return missing("video-bitrate")
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic SubtitleAddReq fields before dry-run or execution.
func (req SubtitleAddReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic SubtitleExtractReq fields before dry-run or execution.
func (req SubtitleExtractReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat(req.Format, req.Output)
}

// Validate checks deterministic SubtitleStripReq fields before dry-run or execution.
func (req SubtitleStripReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic MetadataSetReq fields before dry-run or execution.
func (req MetadataSetReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if err := validateStreamTags(req.StreamTags); err != nil {
		return err
	}
	if err := validateStreamSpecs("keep-stream-metadata", req.KeepStreamMetadata); err != nil {
		return err
	}
	if err := validateDispositions(req.Dispositions); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic AttachmentAddReq fields before dry-run or execution.
func (req AttachmentAddReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic AttachmentExtractReq fields before dry-run or execution.
func (req AttachmentExtractReq) Validate() error {
	return ValidateCommonOpts(req.Common)
}

// Validate checks deterministic AttachmentExtractAllReq fields before dry-run or execution.
func (req AttachmentExtractAllReq) Validate() error {
	return ValidateCommonOpts(req.Common)
}

// Validate checks deterministic GenerateReq fields before dry-run or execution.
func (req GenerateReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.VideoSource == "" && req.AudioSource == "" {
		return &UsageError{Name: "video-source", HintKey: "generate_source", Reason: "set video-source or audio-source"}
	}
	if err := ValidateFilterGraph(req.VideoSource, "video-source"); err != nil {
		return err
	}
	if err := ValidateFilterGraph(req.AudioSource, "audio-source"); err != nil {
		return err
	}
	if err := ValidateNonNegativeDuration(req.Duration, "duration"); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic CaptureReq fields before dry-run or execution.
func (req CaptureReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.InputFormat == "" {
		return missing("input-format")
	}
	if req.Source == "" {
		return missing("source")
	}
	if req.Duration == "" {
		return missing("duration")
	}
	if req.Channels != nil && *req.Channels <= 0 {
		return positiveError("channels")
	}
	if strings.ToLower(strings.TrimSpace(req.InputFormat)) == "lavfi" {
		if err := ValidateFilterGraph(req.Source, "source"); err != nil {
			return err
		}
	}
	if err := ValidateNonNegativeDuration(req.Duration, "duration"); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat("", req.Output)
}

// Validate checks deterministic ExportSDPReq fields before dry-run or execution.
func (req ExportSDPReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}
