package client

import "context"

// SubtitleAddReq configures muxing an external subtitle track into media.
type SubtitleAddReq struct {
	Input          string
	Subtitle       string
	Output         string
	SubtitleCodec  string
	FixSubDuration bool
	FixSubHeartbt  bool
	CanvasSize     string
	Language       string
	Common         CommonOpts
}

// SubtitleAdd muxes a subtitle file alongside input video and audio streams.
func (c *Client) SubtitleAdd(ctx context.Context, req SubtitleAddReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Subtitle == "" {
		return WriteResult{}, missing("subtitle")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := ValidateInputFile(req.Subtitle, "subtitle"); err != nil {
		return WriteResult{}, err
	}
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
	}
	var inArgs []string
	if req.FixSubDuration {
		inArgs = append(inArgs, "-fix_sub_duration")
	}
	if req.CanvasSize != "" {
		inArgs = append(inArgs, "-canvas_size", req.CanvasSize)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input), "-i", fileArg(req.Subtitle))
	outArgs := []string{"-c:v", "copy", "-c:a", "copy"}
	if req.FixSubHeartbt {
		outArgs = append(outArgs, "-fix_sub_duration_heartbeat")
	}
	subCodec := req.SubtitleCodec
	if subCodec == "" {
		subCodec = "srt"
	}
	outArgs = append(outArgs, "-c:s", subCodec)
	if req.Language != "" {
		outArgs = append(outArgs, "-metadata:s:s:0", "language="+req.Language)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input, req.Subtitle}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// SubtitleExtractReq configures extracting a subtitle track.
type SubtitleExtractReq struct {
	Input         string
	Output        string
	Stream        string
	SubtitleCodec string
	SubtitleBSF   string
	Format        string
	Common        CommonOpts
}

// SubtitleExtract extracts one subtitle stream without video or audio.
func (c *Client) SubtitleExtract(ctx context.Context, req SubtitleExtractReq) (WriteResult, error) {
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
	stream := req.Stream
	if stream == "" {
		stream = "0:s:0"
	}
	codec := req.SubtitleCodec
	if codec == "" {
		codec = "copy"
	}
	outArgs := []string{"-vn", "-an", "-map", stream}
	if req.SubtitleBSF != "" {
		outArgs = append(outArgs, "-bsf:s", req.SubtitleBSF)
	}
	outArgs = append(outArgs, "-c:s", codec)
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs:  []string{"-i", fileArg(req.Input)},
		outputArgs: outArgs, format: req.Format,
	})
}

// SubtitleStripReq configures removing subtitle streams (-sn).
type SubtitleStripReq struct {
	Input  string
	Output string
	Common CommonOpts
}

// SubtitleStrip copies non-subtitle streams while removing subtitles (-sn).
func (c *Client) SubtitleStrip(ctx context.Context, req SubtitleStripReq) (WriteResult, error) {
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
		outputArgs: []string{"-sn", "-c", "copy"},
	})
}
