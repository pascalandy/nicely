package client

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// RemuxReq configures lossless stream copy and repackaging.
type RemuxReq struct {
	Input           string
	Output          string
	Format          string
	Maps            []string
	BitstreamFilter string
	VideoBSF        string
	AudioBSF        string
	StreamTag       string
	VideoTag        string
	StripVideo      bool
	StripAudio      bool
	StripSubtitles  bool
	StripData       bool
	Common          CommonOpts
}

// Remux copies streams into a new container with optional mapping or bitstream filters.
func (c *Client) Remux(ctx context.Context, req RemuxReq) (WriteResult, error) {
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
	var outArgs []string
	for _, m := range req.Maps {
		outArgs = append(outArgs, "-map", m)
	}
	if req.StripVideo {
		outArgs = append(outArgs, "-vn")
	}
	if req.StripAudio {
		outArgs = append(outArgs, "-an")
	}
	if req.StripSubtitles {
		outArgs = append(outArgs, "-sn")
	}
	if req.StripData {
		outArgs = append(outArgs, "-dn")
	}
	outArgs = append(outArgs, "-c", "copy")
	if req.BitstreamFilter != "" {
		outArgs = append(outArgs, "-bsf", req.BitstreamFilter)
	}
	if req.VideoBSF != "" {
		outArgs = append(outArgs, "-bsf:v", req.VideoBSF)
	}
	if req.AudioBSF != "" {
		outArgs = append(outArgs, "-bsf:a", req.AudioBSF)
	}
	if req.StreamTag != "" {
		outArgs = append(outArgs, "-tag", req.StreamTag)
	}
	if req.VideoTag != "" {
		outArgs = append(outArgs, "-tag:v", req.VideoTag)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs, format: req.Format,
	})
}

// TrimReq configures time-range extraction.
type TrimReq struct {
	Input         string
	Output        string
	Start         string
	StartEOF      string
	End           string
	Duration      string
	AccurateSeek  *bool
	SeekTimestamp *int
	StreamCopy    bool
	VideoCodec    string
	AudioCodec    string
	Common        CommonOpts
}

// Trim cuts a segment using start, end, duration, or EOF offset.
func (c *Client) Trim(ctx context.Context, req TrimReq) (WriteResult, error) {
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
	if req.Start != "" {
		inArgs = append(inArgs, "-ss", req.Start)
	}
	if req.StartEOF != "" {
		inArgs = append(inArgs, "-sseof", req.StartEOF)
	}
	if req.AccurateSeek != nil {
		if *req.AccurateSeek {
			inArgs = append(inArgs, "-accurate_seek")
		} else {
			inArgs = append(inArgs, "-noaccurate_seek")
		}
	}
	if req.SeekTimestamp != nil {
		inArgs = append(inArgs, "-seek_timestamp", strconv.Itoa(*req.SeekTimestamp))
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))

	var outArgs []string
	if req.End != "" {
		outArgs = append(outArgs, "-to", req.End)
	}
	if req.Duration != "" {
		outArgs = append(outArgs, "-t", req.Duration)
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
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

// ConcatReq configures joining files or looping an input.
type ConcatReq struct {
	Inputs     []string
	Output     string
	StreamLoop *int
	Duration   string
	StreamCopy bool
	VideoCodec string
	AudioCodec string
	Common     CommonOpts
}

// Concat joins media files via the concat demuxer or loops a single input.
func (c *Client) Concat(ctx context.Context, req ConcatReq) (WriteResult, error) {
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
	var inArgs, outArgs []string
	if req.StreamLoop != nil {
		if len(req.Inputs) != 1 {
			return WriteResult{}, &UsageError{Name: "stream-loop", HintKey: "stream_loop", Reason: "stream-loop requires one input file"}
		}
		inArgs = append(inArgs, "-stream_loop", strconv.Itoa(*req.StreamLoop), "-i", fileArg(req.Inputs[0]))
	} else {
		listFile, err := writeConcatList(req.Inputs)
		if err != nil {
			return WriteResult{}, err
		}
		defer func() { _ = os.Remove(listFile) }()
		inArgs = append(inArgs, "-f", "concat", "-safe", "0", "-i", listFile)
	}
	if req.Duration != "" {
		outArgs = append(outArgs, "-t", req.Duration)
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
	return c.runWrite(ctx, writeInvocation{
		inputs: req.Inputs, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

func writeConcatList(inputs []string) (string, error) {
	f, err := os.CreateTemp("", "ncly-ffmpeg-concat-*.txt")
	if err != nil {
		return "", &RuntimeError{Reason: "could not create concat list"}
	}
	var sb strings.Builder
	for _, in := range inputs {
		abs, err := filepath.Abs(in)
		if err != nil {
			_ = f.Close()
			_ = os.Remove(f.Name())
			return "", &RuntimeError{Reason: "could not resolve concat input"}
		}
		if strings.ContainsAny(abs, "\r\n") {
			_ = f.Close()
			_ = os.Remove(f.Name())
			return "", &UsageError{Name: "input", HintKey: "regular", Reason: "concat input path cannot contain newlines"}
		}
		escaped := strings.ReplaceAll(abs, "'", "'\\''")
		sb.WriteString("file '")
		sb.WriteString(escaped)
		sb.WriteString("'\n")
	}
	if _, err := f.WriteString(sb.String()); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return "", &RuntimeError{Reason: "could not write concat list"}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(f.Name())
		return "", &RuntimeError{Reason: "could not close concat list"}
	}
	return f.Name(), nil
}
