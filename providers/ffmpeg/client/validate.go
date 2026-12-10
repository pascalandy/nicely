package client

import "strings"

func validateStreamSpecs(field string, specs []string) error {
	for _, item := range specs {
		spec, val, ok := strings.Cut(item, "=")
		if !ok || spec == "" || val == "" {
			return &UsageError{Name: field, HintKey: "stream_spec", Reason: field + " must be stream=value"}
		}
	}
	return nil
}

func validateDispositions(dispositions []string) error {
	for _, disp := range dispositions {
		spec, val, ok := strings.Cut(disp, "=")
		if !ok || spec == "" || val == "" {
			return &UsageError{Name: "disposition", HintKey: "disposition", Reason: "disposition must be stream=value"}
		}
	}
	return nil
}

func validateStreamTags(tags []string) error {
	for _, st := range tags {
		spec, pair, ok := strings.Cut(st, "=")
		if !ok || spec == "" || pair == "" {
			return &UsageError{Name: "stream-tag", HintKey: "stream_spec", Reason: "stream-tag must be stream=key=value"}
		}
		if k, _, hasEq := strings.Cut(pair, "="); !hasEq || k == "" {
			return &UsageError{Name: "stream-tag", HintKey: "stream_spec", Reason: "stream-tag must be stream=key=value"}
		}
	}
	return nil
}

func validateDurations(pairs ...[2]string) error {
	for _, pair := range pairs {
		if err := ValidateDuration(pair[0], pair[1]); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks deterministic ConvertReq fields before dry-run or execution.
func (req ConvertReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if err := validateConvertReq(req); err != nil {
		return err
	}
	if err := ValidateSingleFileOutputFormat(req.Format, req.Output); err != nil {
		return err
	}
	if err := ValidateFilterGraph(req.VideoFilter, "video-filter"); err != nil {
		return err
	}
	if err := ValidateFilterGraph(req.AudioFilter, "audio-filter"); err != nil {
		return err
	}
	if err := ValidateDuration(req.Start, "start"); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}

// Validate checks deterministic RemuxReq fields before dry-run or execution.
func (req RemuxReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat(req.Format, req.Output)
}

// Validate checks deterministic TrimReq fields before dry-run or execution.
func (req TrimReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if err := ValidateSingleFileOutputFormat("", req.Output); err != nil {
		return err
	}
	if err := validateDurations(
		[2]string{req.Start, "start"},
		[2]string{req.StartEOF, "start-eof"},
		[2]string{req.End, "end"},
	); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}

// Validate checks deterministic ConcatReq fields before dry-run or execution.
func (req ConcatReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.StreamLoop != nil && len(req.Inputs) != 1 {
		return &UsageError{Name: "stream-loop", HintKey: "stream_loop", Reason: "stream-loop requires one input file"}
	}
	if err := ValidateSingleFileOutputFormat("", req.Output); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}

// Validate checks deterministic MuxReq fields before dry-run or execution.
func (req MuxReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.AudioRate != nil && *req.AudioRate <= 0 {
		return positiveError("audio-rate")
	}
	if req.ShortestBufDuration != nil && *req.ShortestBufDuration < 0 {
		return nonNegativeError("shortest-buf-duration")
	}
	if req.ITSScale != nil && *req.ITSScale <= 0 {
		return positiveError("its-scale")
	}
	if err := ValidateDuration(req.ITSOffset, "its-offset"); err != nil {
		return err
	}
	if err := validateDispositions(req.Dispositions); err != nil {
		return err
	}
	if err := validateStreamSpecs("stream-codec", req.StreamCodecs); err != nil {
		return err
	}
	if err := validateStreamSpecs("stream-bitrate", req.StreamBitrates); err != nil {
		return err
	}
	if err := validateStreamSpecs("stream-channels", req.StreamChannels); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat(req.Format, req.Output)
}

// Validate checks deterministic FilterReq fields before dry-run or execution.
func (req FilterReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.LoopbackCodec != "" && len(req.Inputs) == 0 {
		return missing("input")
	}
	if err := ValidateFilterGraph(req.Graph, "graph"); err != nil {
		return err
	}
	if err := ValidateNonNegativeDuration(req.Duration, "duration"); err != nil {
		return err
	}
	return ValidateSingleFileOutputFormat(req.Format, req.Output)
}

// Validate checks deterministic InspectReq fields before execution.
func (req InspectReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if err := ValidateInspectLogLevel(req.Common.LogLevel); err != nil {
		return err
	}
	return ValidateNonNegativeDuration(req.Duration, "duration")
}

// Validate checks deterministic VerifyReq fields before execution.
func (req VerifyReq) Validate() error {
	if err := ValidateCommonOpts(req.Common); err != nil {
		return err
	}
	if req.MaxErrorRate != nil && (*req.MaxErrorRate < 0 || *req.MaxErrorRate > 1) {
		return &UsageError{Name: "max-error-rate", HintKey: "error_rate_range", Reason: "max-error-rate must be between 0.0 and 1.0"}
	}
	return nil
}

// Validate checks deterministic MetadataReadReq fields before execution.
func (req MetadataReadReq) Validate() error {
	return ValidateCommonOpts(req.Common)
}
