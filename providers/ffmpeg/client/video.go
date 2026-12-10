package client

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// VideoGIFReq configures converting a video clip into a palette-optimized GIF.
type VideoGIFReq struct {
	Input    string
	Output   string
	FPS      int
	Width    int
	Start    string
	Duration string
	Common   CommonOpts
}

// VideoGIF converts a video to an animated GIF via palettegen and paletteuse.
func (c *Client) VideoGIF(ctx context.Context, req VideoGIFReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	fps := req.FPS
	if fps <= 0 {
		fps = 10
	}
	width := req.Width
	if width <= 0 {
		width = 320
	}
	var inArgs []string
	if req.Start != "" {
		inArgs = append(inArgs, "-ss", req.Start)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))
	graph := fmt.Sprintf("[0:v]fps=%d,scale=%d:-1:flags=lanczos,split[a][b];[a]palettegen[p];[b][p]paletteuse", fps, width)
	var outArgs []string
	if req.Duration != "" {
		outArgs = append(outArgs, "-t", req.Duration)
	}
	outArgs = append(outArgs, "-filter_complex", graph)
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs, format: "gif",
	})
}

// VideoFramesReq configures extracting image frames via image2.
type VideoFramesReq struct {
	Input    string
	Output   string
	Rate     string
	Frames   *int
	Start    string
	Duration string
	Scale    string
	Common   CommonOpts
}

// VideoFrames extracts frames to a single image or image2 printf pattern.
func (c *Client) VideoFrames(ctx context.Context, req VideoFramesReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if req.Frames != nil && *req.Frames <= 0 {
		return WriteResult{}, positiveError("frames")
	}
	var inArgs []string
	if req.Start != "" {
		inArgs = append(inArgs, "-ss", req.Start)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))
	var outArgs []string
	if req.Duration != "" {
		outArgs = append(outArgs, "-t", req.Duration)
	}
	if req.Rate != "" {
		outArgs = append(outArgs, "-r", req.Rate)
	}
	if req.Frames != nil {
		outArgs = append(outArgs, "-frames:v", strconv.Itoa(*req.Frames))
	}
	if req.Scale != "" {
		outArgs = append(outArgs, "-filter:v", "scale="+req.Scale)
	}
	pattern := IsPattern(req.Output)
	if pattern {
		if err := ValidateOutputPattern(req.Input, req.Output, "output"); err != nil {
			return WriteResult{}, err
		}
	}
	res, err := c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs, format: "image2", direct: pattern,
	})
	if err != nil {
		return WriteResult{}, err
	}
	if pattern {
		if matched, listErr := PatternMatches(req.Output); listErr == nil {
			res.Outputs = matched
		}
	}
	return res, nil
}

// VideoFromImagesReq configures assembling numbered images into a video.
type VideoFromImagesReq struct {
	Pattern     string
	Output      string
	FrameRate   string
	VideoCodec  string
	PixelFormat string
	Common      CommonOpts
}

// VideoFromImages encodes an image2 sequence pattern into a video file.
func (c *Client) VideoFromImages(ctx context.Context, req VideoFromImagesReq) (WriteResult, error) {
	if req.Pattern == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	inArgs := []string{"-f", "image2"}
	if req.FrameRate != "" {
		inArgs = append(inArgs, "-r", req.FrameRate)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Pattern))
	var outArgs []string
	codec := req.VideoCodec
	if codec == "" {
		codec = "libx264"
	}
	outArgs = append(outArgs, "-c:v", codec)
	pix := req.PixelFormat
	if pix == "" {
		pix = "yuv420p"
	}
	outArgs = append(outArgs, "-pix_fmt", pix)
	return c.runWrite(ctx, writeInvocation{
		output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// VideoScaleReq configures scaling, filtering, frame rate, and aspect ratio.
type VideoScaleReq struct {
	Input         string
	Output        string
	Filter        string
	Size          string
	SWSFlags      string
	Rate          string
	FPSMax        string
	FPSMode       string
	ForceFPS      bool
	Aspect        string
	PixelFormat   string
	VideoCodec    string
	Autorotate    *bool
	Autoscale     *bool
	ApplyCropping string
	Common        CommonOpts
}

// VideoScale transforms video dimensions, frame rate, aspect ratio, or cropping.
func (c *Client) VideoScale(ctx context.Context, req VideoScaleReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := ValidateFPSMode(req.FPSMode); err != nil {
		return WriteResult{}, err
	}
	if req.Rate != "" && req.FPSMax != "" {
		return WriteResult{}, &UsageError{Name: "fps-max", HintKey: "rate_or_fps_max", Reason: "ffmpeg cannot set both -r and -fpsmax on one stream"}
	}
	var inArgs []string
	if req.Autorotate != nil {
		if *req.Autorotate {
			inArgs = append(inArgs, "-autorotate")
		} else {
			inArgs = append(inArgs, "-noautorotate")
		}
	}
	if req.ApplyCropping != "" {
		inArgs = append(inArgs, "-apply_cropping", req.ApplyCropping)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))

	var outArgs []string
	if req.Filter != "" {
		outArgs = append(outArgs, "-filter:v", req.Filter)
	}
	if req.Size != "" {
		outArgs = append(outArgs, "-s", req.Size)
	}
	if req.SWSFlags != "" {
		outArgs = append(outArgs, "-sws_flags", req.SWSFlags)
	}
	if req.Rate != "" {
		outArgs = append(outArgs, "-r", req.Rate)
	}
	if req.FPSMax != "" {
		outArgs = append(outArgs, "-fpsmax", req.FPSMax)
	}
	if req.FPSMode != "" {
		outArgs = append(outArgs, "-fps_mode", req.FPSMode)
	}
	if req.ForceFPS {
		outArgs = append(outArgs, "-force_fps")
	}
	if req.Aspect != "" {
		outArgs = append(outArgs, "-aspect", req.Aspect)
	}
	if req.Autoscale != nil {
		if *req.Autoscale {
			outArgs = append(outArgs, "-autoscale")
		} else {
			outArgs = append(outArgs, "-noautoscale")
		}
	}
	if req.PixelFormat != "" {
		outArgs = append(outArgs, "-pix_fmt", req.PixelFormat)
	}
	if req.VideoCodec != "" {
		outArgs = append(outArgs, "-c:v", req.VideoCodec)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// VideoTwoPassReq configures two-pass VBR video encoding.
type VideoTwoPassReq struct {
	Input        string
	Output       string
	VideoCodec   string
	VideoBitrate string
	AudioCodec   string
	PassLogFile  string
	Common       CommonOpts
}

// VideoTwoPass runs pass 1 to null and pass 2 to a staged output file.
func (c *Client) VideoTwoPass(ctx context.Context, req VideoTwoPassReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if req.VideoBitrate == "" {
		return WriteResult{}, missing("video-bitrate")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := validateWritePaths(req.Input, req.Output); err != nil {
		return WriteResult{}, err
	}
	if req.PassLogFile != "" {
		for _, logPath := range PassLogFiles(req.PassLogFile) {
			if err := ValidateOutputFile(logPath, "pass-log-file"); err != nil {
				return WriteResult{}, err
			}
			if err := ValidateDistinctPaths(req.Input, logPath, "pass-log-file"); err != nil {
				return WriteResult{}, err
			}
			if err := ValidateDistinctPaths(req.Output, logPath, "pass-log-file"); err != nil {
				return WriteResult{}, err
			}
		}
	}
	b, err := buildCommonArgs(req.Common)
	if err != nil {
		return WriteResult{}, err
	}
	codec := req.VideoCodec
	if codec == "" {
		codec = "libx264"
	}
	logPrefix := req.PassLogFile
	if logPrefix == "" {
		dir, mkErr := os.MkdirTemp("", "ncly-ffmpeg-2pass-")
		if mkErr != nil {
			return WriteResult{}, &RuntimeError{Reason: "could not create two-pass log directory"}
		}
		defer func() { _ = os.RemoveAll(dir) }()
		logPrefix = filepath.Join(dir, "ffmpeg2pass")
	}

	// Pass 1 writes analysis logs without producing media output.
	pass1 := append([]string{}, b.global...)
	pass1 = append(pass1, "-y")
	pass1 = append(pass1, b.input...)
	pass1 = append(pass1, "-i", fileArg(req.Input))
	pass1 = append(pass1, "-c:v", codec, "-b:v", req.VideoBitrate, "-pass", "1", "-passlogfile", fileArg(logPrefix), "-an", "-f", "null", "-")
	if _, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: discardOutput, input: req.Input, extraEnv: b.env, args: pass1,
	}); err != nil {
		return WriteResult{}, err
	}

	// Pass 2 encodes into a staged destination using pass 1 statistics.
	outArgs := []string{"-c:v", codec, "-b:v", req.VideoBitrate, "-pass", "2", "-passlogfile", fileArg(logPrefix)}
	if req.AudioCodec != "" {
		outArgs = append(outArgs, "-c:a", req.AudioCodec)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: []string{"-i", fileArg(req.Input)}, outputArgs: outArgs,
	})
}

// PassLogFiles returns the analysis log paths written by ffmpeg two-pass encoding.
func PassLogFiles(prefix string) []string {
	if prefix == "" {
		return nil
	}
	return []string{prefix + "-0.log", prefix + "-0.log.mbtree"}
}
