package client

import (
	"context"
	"net"
	"os"
)

// GenerateReq configures synthesizing test media via lavfi virtual inputs.
type GenerateReq struct {
	Output      string
	VideoSource string
	AudioSource string
	Duration    string
	VideoCodec  string
	AudioCodec  string
	PixelFormat string
	Tags        []string
	Common      CommonOpts
}

// Generate creates synthetic video and/or audio media with -f lavfi.
func (c *Client) Generate(ctx context.Context, req GenerateReq) (WriteResult, error) {
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if req.VideoSource == "" && req.AudioSource == "" {
		return WriteResult{}, &UsageError{Name: "video-source", HintKey: "generate_source", Reason: "set video-source or audio-source"}
	}
	var inArgs, outArgs []string
	if req.VideoSource != "" {
		inArgs = append(inArgs, "-f", "lavfi", "-i", req.VideoSource)
	}
	if req.AudioSource != "" {
		inArgs = append(inArgs, "-f", "lavfi", "-i", req.AudioSource)
	}
	if req.Duration != "" {
		outArgs = append(outArgs, "-t", req.Duration)
	}
	if req.VideoCodec != "" {
		outArgs = append(outArgs, "-c:v", req.VideoCodec)
	}
	if req.PixelFormat != "" {
		outArgs = append(outArgs, "-pix_fmt", req.PixelFormat)
	}
	if req.AudioCodec != "" {
		outArgs = append(outArgs, "-c:a", req.AudioCodec)
	}
	for _, tag := range req.Tags {
		outArgs = append(outArgs, "-metadata", tag)
	}
	return c.runWrite(ctx, writeInvocation{
		output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// ExportSDPReq configures writing an RTP SDP description file.
type ExportSDPReq struct {
	Input      string
	Output     string
	Duration   string
	VideoCodec string
	Common     CommonOpts
}

// ExportSDP emits an SDP file for a media stream using an ephemeral loopback RTP sink.
func (c *Client) ExportSDP(ctx context.Context, req ExportSDPReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := validateWritePaths(req.Input, req.Output); err != nil {
		return WriteResult{}, err
	}
	b, err := buildCommonArgs(req.Common)
	if err != nil {
		return WriteResult{}, err
	}
	staged, err := stageOutput(req.Output)
	if err != nil {
		return WriteResult{}, err
	}
	defer staged.cleanup()
	if err := staged.closeForFFmpeg(); err != nil {
		return WriteResult{}, err
	}
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not allocate loopback RTP port"}
	}
	addr := conn.LocalAddr().String()
	_ = conn.Close()

	dur := req.Duration
	if dur == "" {
		dur = "0.1"
	}
	codec := req.VideoCodec
	if codec == "" {
		codec = "libx264"
	}
	args := append([]string{}, b.global...)
	args = append(args, "-y")
	args = append(args, b.input...)
	args = append(args, "-i", fileArg(req.Input))
	args = append(args, "-t", dur, "-an", "-c:v", codec, "-f", "rtp", "-sdp_file", fileArg(staged.file.Name()), "rtp://"+addr)
	if _, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: discardOutput, input: req.Input, extraEnv: b.env, args: args,
	}); err != nil {
		return WriteResult{}, err
	}
	if err := staged.publish(); err != nil {
		return WriteResult{}, err
	}
	res := WriteResult{Output: req.Output}
	if info, statErr := os.Stat(req.Output); statErr == nil {
		res.SizeBytes = info.Size()
	}
	return res, nil
}
