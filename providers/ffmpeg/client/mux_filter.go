package client

import (
	"context"
	"strconv"
	"strings"
)

// MuxReq configures multi-input stream mapping, programs, and stream groups.
type MuxReq struct {
	Inputs              []string
	Output              string
	Format              string
	Maps                []string
	ISync               *int
	ITSOffset           string
	ITSScale            *float64
	AudioPad            bool
	Shortest            bool
	ShortestBufDuration *float64
	Programs            []string
	StreamGroups        []string
	StreamIDs           []string
	Dispositions        []string
	StreamCodecs        []string
	StreamBitrates      []string
	StreamChannels      []string
	VideoCodec          string
	AudioCodec          string
	StreamCopy          bool
	AudioRate           *int
	Common              CommonOpts
}

// Mux combines streams from one or more inputs with explicit mapping.
func (c *Client) Mux(ctx context.Context, req MuxReq) (WriteResult, error) {
	if len(req.Inputs) == 0 {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	for _, in := range req.Inputs {
		if err := ValidateInputFile(in, "input"); err != nil {
			return WriteResult{}, err
		}
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	var inArgs []string
	for i, in := range req.Inputs {
		if i == 0 {
			if req.ISync != nil {
				inArgs = append(inArgs, "-isync", strconv.Itoa(*req.ISync))
			}
			if req.ITSOffset != "" {
				inArgs = append(inArgs, "-itsoffset", req.ITSOffset)
			}
			if req.ITSScale != nil {
				inArgs = append(inArgs, "-itsscale", strconv.FormatFloat(*req.ITSScale, 'f', -1, 64))
			}
		}
		inArgs = append(inArgs, "-i", fileArg(in))
	}
	var outArgs []string
	for _, m := range req.Maps {
		outArgs = append(outArgs, "-map", m)
	}
	if req.AudioPad {
		outArgs = append(outArgs, "-apad")
	}
	if req.Shortest {
		outArgs = append(outArgs, "-shortest")
	}
	if req.ShortestBufDuration != nil {
		outArgs = append(outArgs, "-shortest_buf_duration", strconv.FormatFloat(*req.ShortestBufDuration, 'f', -1, 64))
	}
	if req.StreamCopy {
		outArgs = append(outArgs, "-c", "copy")
	} else {
		if req.VideoCodec != "" {
			outArgs = append(outArgs, "-c:v", req.VideoCodec)
		}
		if req.AudioCodec != "" {
			outArgs = append(outArgs, "-c:a", req.AudioCodec)
		}
	}
	if req.AudioRate != nil {
		outArgs = append(outArgs, "-ar", strconv.Itoa(*req.AudioRate))
	}
	for _, p := range req.Programs {
		outArgs = append(outArgs, "-program", p)
	}
	for _, sg := range req.StreamGroups {
		outArgs = append(outArgs, "-stream_group", sg)
	}
	for _, sid := range req.StreamIDs {
		outArgs = append(outArgs, "-streamid", sid)
	}
	outArgs, err := appendDispositions(outArgs, req.Dispositions)
	if err != nil {
		return WriteResult{}, err
	}
	outArgs, err = appendStreamSpecs(outArgs, "-c:", "stream-codec", req.StreamCodecs)
	if err != nil {
		return WriteResult{}, err
	}
	outArgs, err = appendStreamSpecs(outArgs, "-b:", "stream-bitrate", req.StreamBitrates)
	if err != nil {
		return WriteResult{}, err
	}
	outArgs, err = appendStreamSpecs(outArgs, "-ac:", "stream-channels", req.StreamChannels)
	if err != nil {
		return WriteResult{}, err
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: req.Inputs, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs, format: req.Format,
	})
}

func appendStreamSpecs(outArgs []string, prefix, field string, specs []string) ([]string, error) {
	for _, item := range specs {
		spec, val, ok := strings.Cut(item, "=")
		if !ok || spec == "" || val == "" {
			return nil, &UsageError{Name: field, HintKey: "stream_spec", Reason: field + " must be stream=value"}
		}
		outArgs = append(outArgs, prefix+spec, val)
	}
	return outArgs, nil
}

// FilterReq configures a complex filtergraph across zero or more inputs.
type FilterReq struct {
	Inputs         []string
	Output         string
	Graph          string
	Maps           []string
	Duration       string
	LoopbackCodec  string
	LoopbackStream string
	LoopbackTarget string
	VideoCodec     string
	AudioCodec     string
	PixelFormat    string
	Format         string
	Common         CommonOpts
}

// FilterComplex applies -filter_complex across inputs and writes a staged output.
func (c *Client) FilterComplex(ctx context.Context, req FilterReq) (WriteResult, error) {
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if req.Graph == "" {
		return WriteResult{}, missing("graph")
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	for _, in := range req.Inputs {
		if err := ValidateInputFile(in, "input"); err != nil {
			return WriteResult{}, err
		}
	}
	var inArgs, outArgs []string
	for _, in := range req.Inputs {
		inArgs = append(inArgs, "-i", fileArg(in))
	}
	if req.LoopbackCodec != "" {
		stream := req.LoopbackStream
		if stream == "" {
			stream = "0:v:0"
		}
		target := req.LoopbackTarget
		if target == "" {
			target = "0:0"
		}
		inArgs = append(inArgs, "-map", stream, "-c:v", req.LoopbackCodec, "-f", "null", "-", "-dec", target)
	}
	outArgs = append(outArgs, "-filter_complex", req.Graph)
	if req.Duration != "" {
		outArgs = append(outArgs, "-t", req.Duration)
	}
	for _, m := range req.Maps {
		outArgs = append(outArgs, "-map", m)
	}
	if req.VideoCodec != "" {
		outArgs = append(outArgs, "-c:v", req.VideoCodec)
	}
	if req.AudioCodec != "" {
		outArgs = append(outArgs, "-c:a", req.AudioCodec)
	}
	if req.PixelFormat != "" {
		outArgs = append(outArgs, "-pix_fmt", req.PixelFormat)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: req.Inputs, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs, format: req.Format,
	})
}
