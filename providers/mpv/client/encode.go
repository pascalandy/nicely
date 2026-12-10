package client

import (
	"context"
	"strconv"
	"strings"
)

type EncodeReq struct {
	Input          string
	Output         string
	Force          bool
	Format         string
	FormatOpts     []string
	VideoCodec     string
	VideoOpts      []string
	AudioCodec     string
	AudioOpts      []string
	RawTimestamps  bool
	CopyMetadata   string
	SetMetadata    []string
	RemoveMetadata []string
	NoAudio        bool
	NoVideo        bool
	Tracks         TrackOpts
	Range          RangeOpts
	Filters        FilterOpts
	Common         CommonOpts
}

type EncodeResult struct {
	Output              string `json:"output"`
	Bytes               int64  `json:"bytes"`
	VideoBytes          int64  `json:"video_bytes"`
	AudioBytes          int64  `json:"audio_bytes"`
	MuxingOverheadBytes int64  `json:"muxing_overhead_bytes"`
}

func ValidateEncodeReq(req EncodeReq) ([]string, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return nil, err
	}
	if err := ValidateOutputFile(req.Output, "output"); err != nil {
		return nil, err
	}
	if err := ValidateDistinctPaths(req.Input, req.Output, "output"); err != nil {
		return nil, err
	}
	if req.NoAudio && req.NoVideo {
		return nil, &UsageError{Name: "no-video", HintKey: "no_streams", Reason: "cannot disable both audio and video"}
	}
	if err := validateChoice("copy-metadata", req.CopyMetadata, []string{"yes", "no"}); err != nil {
		return nil, err
	}

	var args []string
	if req.Format != "" {
		args = append(args, "--of="+req.Format)
	}
	if len(req.FormatOpts) > 0 {
		encoded, err := validateKeyValues("format-opt", req.FormatOpts)
		if err != nil {
			return nil, err
		}
		args = append(args, "--ofopts="+encoded)
	}
	if req.VideoCodec != "" {
		args = append(args, "--ovc="+req.VideoCodec)
	}
	if len(req.VideoOpts) > 0 {
		encoded, err := validateKeyValues("video-opt", req.VideoOpts)
		if err != nil {
			return nil, err
		}
		args = append(args, "--ovcopts="+encoded)
	}
	if req.AudioCodec != "" {
		args = append(args, "--oac="+req.AudioCodec)
	}
	if len(req.AudioOpts) > 0 {
		encoded, err := validateKeyValues("audio-opt", req.AudioOpts)
		if err != nil {
			return nil, err
		}
		args = append(args, "--oacopts="+encoded)
	}
	if req.RawTimestamps {
		args = append(args, "--orawts")
	}
	if req.CopyMetadata != "" {
		args = append(args, "--ocopy-metadata="+req.CopyMetadata)
	}
	if len(req.SetMetadata) > 0 {
		encoded, err := validateKeyValues("set-metadata", req.SetMetadata)
		if err != nil {
			return nil, err
		}
		args = append(args, "--oset-metadata="+encoded)
	}
	if len(req.RemoveMetadata) > 0 {
		args = append(args, "--oremove-metadata="+strings.Join(req.RemoveMetadata, ","))
	}
	if req.NoAudio {
		args = append(args, "--no-audio")
	}
	if req.NoVideo {
		args = append(args, "--no-video")
	}
	for _, build := range []func() ([]string, error){
		func() ([]string, error) { return BuildCommonArgs(req.Common) },
		func() ([]string, error) { return BuildTrackArgs(req.Tracks) },
		func() ([]string, error) { return BuildRangeArgs(req.Range) },
		func() ([]string, error) { return BuildFilterArgs(req.Filters) },
	} {
		extra, err := build()
		if err != nil {
			return nil, err
		}
		args = append(args, extra...)
	}
	return args, nil
}

func (c *Client) Encode(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	optArgs, err := ValidateEncodeReq(req)
	if err != nil {
		return EncodeResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return EncodeResult{}, err
	}
	defer staged.cleanup()

	args := append(HeadlessBaseArgs(), "--o="+staged.path)
	args = append(args, optArgs...)
	args = append(args, "--", FileArg(req.Input))

	raw, err := c.invoke(ctx, req.Input, modeEncode, smallOutput, runTimeout, args...)
	if err != nil {
		return EncodeResult{}, err
	}
	videoBytes, audioBytes, overheadBytes, err := parseEncodeStats(raw.stdout)
	if err != nil {
		return EncodeResult{}, err
	}
	size, err := staged.publish(req.Force)
	if err != nil {
		return EncodeResult{}, err
	}
	return EncodeResult{
		Output:              req.Output,
		Bytes:               size,
		VideoBytes:          videoBytes,
		AudioBytes:          audioBytes,
		MuxingOverheadBytes: overheadBytes,
	}, nil
}

// EncodeVideoOnly transcodes video without audio.
func (c *Client) EncodeVideoOnly(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	req.NoAudio = true
	return c.Encode(ctx, req)
}

// EncodeAudioOnly transcodes audio without video.
func (c *Client) EncodeAudioOnly(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	req.NoVideo = true
	return c.Encode(ctx, req)
}

// EncodeTrim transcodes a bounded time range.
func (c *Client) EncodeTrim(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	return c.Encode(ctx, req)
}

// EncodeRawTimestamps transcodes while preserving input packet timestamps.
func (c *Client) EncodeRawTimestamps(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	req.RawTimestamps = true
	return c.Encode(ctx, req)
}

// EncodeMetadata transcodes while updating container metadata tags.
func (c *Client) EncodeMetadata(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	return c.Encode(ctx, req)
}

// EncodeFiltered transcodes with video, audio, speed, or subtitle filters.
func (c *Client) EncodeFiltered(ctx context.Context, req EncodeReq) (EncodeResult, error) {
	return c.Encode(ctx, req)
}

func parseEncodeStats(stdout []byte) (int64, int64, int64, error) {
	var videoBytes, audioBytes, overheadBytes int64
	var sawVideo, sawAudio, sawOverhead bool
	for line := range strings.SplitSeq(string(stdout), "\n") {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(trimmed, "[encode] video: encoded "); ok {
			n, valid := parseByteCount(rest)
			if !valid {
				return 0, 0, 0, &RuntimeError{Reason: "mpv returned malformed video encode count"}
			}
			videoBytes = n
			sawVideo = true
		} else if rest, ok := strings.CutPrefix(trimmed, "[encode] audio: encoded "); ok {
			n, valid := parseByteCount(rest)
			if !valid {
				return 0, 0, 0, &RuntimeError{Reason: "mpv returned malformed audio encode count"}
			}
			audioBytes = n
			sawAudio = true
		} else if rest, ok := strings.CutPrefix(trimmed, "[encode] muxing overhead "); ok {
			n, valid := parseByteCount(rest)
			if !valid {
				return 0, 0, 0, &RuntimeError{Reason: "mpv returned malformed muxing overhead count"}
			}
			overheadBytes = n
			sawOverhead = true
		}
	}
	if !sawOverhead || (!sawVideo && !sawAudio) {
		return 0, 0, 0, &RuntimeError{Reason: "mpv returned incomplete encode summary"}
	}
	return videoBytes, audioBytes, overheadBytes, nil
}

func parseByteCount(rest string) (int64, bool) {
	numStr, ok := strings.CutSuffix(strings.TrimSpace(rest), " bytes")
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(numStr), 10, 64)
	return n, err == nil && n >= 0
}
