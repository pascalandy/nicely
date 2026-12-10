package client

import (
	"context"
	"strconv"
)

// AudioExtractReq configures extracting audio without video (-vn).
type AudioExtractReq struct {
	Input        string
	Output       string
	Codec        string
	Bitrate      string
	SampleRate   *int
	Channels     *int
	SampleFormat string
	Quality      string
	Filter       string
	Common       CommonOpts
}

// AudioExtract strips video (-vn) and writes the audio stream to output.
func (c *Client) AudioExtract(ctx context.Context, req AudioExtractReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	inArgs := []string{"-i", fileArg(req.Input)}
	outArgs := []string{"-vn"}
	if req.Codec != "" {
		outArgs = append(outArgs, "-c:a", req.Codec)
	}
	if req.Bitrate != "" {
		outArgs = append(outArgs, "-b:a", req.Bitrate)
	}
	if req.SampleRate != nil {
		outArgs = append(outArgs, "-ar", strconv.Itoa(*req.SampleRate))
	}
	if req.Channels != nil {
		outArgs = append(outArgs, "-ac", strconv.Itoa(*req.Channels))
	}
	if req.SampleFormat != "" {
		outArgs = append(outArgs, "-sample_fmt", req.SampleFormat)
	}
	if req.Quality != "" {
		outArgs = append(outArgs, "-q:a", req.Quality)
	}
	if req.Filter != "" {
		outArgs = append(outArgs, "-filter:a", req.Filter)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// AudioConvertReq configures audio resampling, channel layout, and filtering.
type AudioConvertReq struct {
	Input          string
	Output         string
	Codec          string
	Bitrate        string
	SampleRate     *int
	Channels       *int
	SampleFormat   string
	ChannelLayout  string
	GuessLayoutMax *int
	Quality        string
	Filter         string
	ID3v2Version   *int
	AudioPad       bool
	Common         CommonOpts
}

// AudioConvert transcodes or filters an audio file.
func (c *Client) AudioConvert(ctx context.Context, req AudioConvertReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	var inArgs []string
	if req.GuessLayoutMax != nil {
		inArgs = append(inArgs, "-guess_layout_max", strconv.Itoa(*req.GuessLayoutMax))
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))
	outArgs := []string{"-vn"}
	if req.Codec != "" {
		outArgs = append(outArgs, "-c:a", req.Codec)
	}
	if req.Bitrate != "" {
		outArgs = append(outArgs, "-b:a", req.Bitrate)
	}
	if req.SampleRate != nil {
		outArgs = append(outArgs, "-ar", strconv.Itoa(*req.SampleRate))
	}
	if req.Channels != nil {
		outArgs = append(outArgs, "-ac", strconv.Itoa(*req.Channels))
	}
	if req.SampleFormat != "" {
		outArgs = append(outArgs, "-sample_fmt", req.SampleFormat)
	}
	if req.ChannelLayout != "" {
		outArgs = append(outArgs, "-channel_layout", req.ChannelLayout)
	}
	if req.Quality != "" {
		outArgs = append(outArgs, "-q:a", req.Quality)
	}
	if req.Filter != "" {
		outArgs = append(outArgs, "-filter:a", req.Filter)
	}
	if req.ID3v2Version != nil {
		outArgs = append(outArgs, "-id3v2_version", strconv.Itoa(*req.ID3v2Version))
	}
	if req.AudioPad {
		outArgs = append(outArgs, "-apad")
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// AudioStripReq configures removing all audio streams (-an).
type AudioStripReq struct {
	Input  string
	Output string
	Common CommonOpts
}

// AudioStrip copies video streams while removing audio (-an).
func (c *Client) AudioStrip(ctx context.Context, req AudioStripReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs:  []string{"-i", fileArg(req.Input)},
		outputArgs: []string{"-an", "-c:v", "copy"},
	})
}
