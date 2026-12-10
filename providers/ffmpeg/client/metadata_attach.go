package client

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MetadataSetReq configures container, stream, display, HDR, and timecode metadata.
type MetadataSetReq struct {
	Input            string
	Output           string
	Tags             []string
	KeepMetadata     []string
	MapMetadata      string
	MapChapters      string
	Dispositions     []string
	Timestamp        string
	DisplayRotation  *float64
	DisplayHFlip     bool
	DisplayVFlip     bool
	Stereo3D         string
	MasteringDisplay string
	ContentLight     string
	Timecode         string
	FrameRate        string
	Size             string
	StreamCopy       bool
	Common           CommonOpts
}

// MetadataSet writes container, stream, display, HDR, or timecode metadata.
func (c *Client) MetadataSet(ctx context.Context, req MetadataSetReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	var inArgs []string
	if req.DisplayRotation != nil {
		inArgs = append(inArgs, "-display_rotation", strconv.FormatFloat(*req.DisplayRotation, 'f', -1, 64))
	}
	if req.DisplayHFlip {
		inArgs = append(inArgs, "-display_hflip")
	}
	if req.DisplayVFlip {
		inArgs = append(inArgs, "-display_vflip")
	}
	if req.MasteringDisplay != "" {
		inArgs = append(inArgs, "-mastering_display", req.MasteringDisplay)
	}
	if req.ContentLight != "" {
		inArgs = append(inArgs, "-content_light", req.ContentLight)
	}
	inArgs = append(inArgs, "-i", fileArg(req.Input))

	var outArgs []string
	if req.StreamCopy {
		outArgs = append(outArgs, "-c", "copy")
	}
	if req.Stereo3D != "" {
		outArgs = append(outArgs, "-stereo3d", req.Stereo3D)
	}
	if req.Timecode != "" {
		outArgs = append(outArgs, "-timecode", req.Timecode)
	}
	if req.FrameRate != "" {
		outArgs = append(outArgs, "-r", req.FrameRate)
	}
	if req.Size != "" {
		outArgs = append(outArgs, "-s", req.Size)
	}
	for _, tag := range req.Tags {
		outArgs = append(outArgs, "-metadata", tag)
	}
	for _, keep := range req.KeepMetadata {
		outArgs = append(outArgs, "-keep_metadata:g", keep)
	}
	if req.MapMetadata != "" {
		outArgs = append(outArgs, "-map_metadata", req.MapMetadata)
	}
	if req.MapChapters != "" {
		outArgs = append(outArgs, "-map_chapters", req.MapChapters)
	}
	outArgs, err := appendDispositions(outArgs, req.Dispositions)
	if err != nil {
		return WriteResult{}, err
	}
	if req.Timestamp != "" {
		outArgs = append(outArgs, "-timestamp", req.Timestamp)
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input}, output: req.Output, common: req.Common,
		inputArgs: inArgs, outputArgs: outArgs,
	})
}

func appendDispositions(outArgs, dispositions []string) ([]string, error) {
	for _, disp := range dispositions {
		spec, val, ok := strings.Cut(disp, "=")
		if !ok || spec == "" || val == "" {
			return nil, &UsageError{Name: "disposition", HintKey: "disposition", Reason: "disposition must be stream=value"}
		}
		outArgs = append(outArgs, "-disposition:"+spec, val)
	}
	return outArgs, nil
}

// AttachmentAddReq configures attaching a file to a Matroska container.
type AttachmentAddReq struct {
	Input    string
	File     string
	Output   string
	MimeType string
	Common   CommonOpts
}

// AttachmentAdd embeds an attachment file into a container.
func (c *Client) AttachmentAdd(ctx context.Context, req AttachmentAddReq) (WriteResult, error) {
	if req.Input == "" {
		return WriteResult{}, missing("input")
	}
	if req.File == "" {
		return WriteResult{}, missing("file")
	}
	if req.Output == "" {
		return WriteResult{}, missing("output")
	}
	if err := ValidateInputFile(req.Input, "input"); err != nil {
		return WriteResult{}, err
	}
	if err := ValidateInputFile(req.File, "file"); err != nil {
		return WriteResult{}, err
	}
	mime := req.MimeType
	if mime == "" {
		mime = "application/octet-stream"
	}
	return c.runWrite(ctx, writeInvocation{
		inputs: []string{req.Input, req.File}, output: req.Output, common: req.Common,
		inputArgs:  []string{"-i", fileArg(req.Input)},
		outputArgs: []string{"-c", "copy", "-attach", fileArg(req.File), "-metadata:s:t", "mimetype=" + mime},
	})
}

// AttachmentExtractReq configures dumping an embedded attachment stream.
type AttachmentExtractReq struct {
	Input  string
	Output string
	Stream string
	Common CommonOpts
}

// AttachmentExtract dumps one attachment stream via -dump_attachment.
func (c *Client) AttachmentExtract(ctx context.Context, req AttachmentExtractReq) (WriteResult, error) {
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
	resolved, existingInfo, err := resolveOutputTarget(req.Output, "output")
	if err != nil {
		return WriteResult{}, err
	}
	dir, _ := filepath.Split(resolved)
	if dir == "" {
		dir = "."
	}
	tmpDir, err := os.MkdirTemp(dir, ".ncly-ffmpeg-att-*")
	if err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not stage ffmpeg attachment directory"}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	payload := filepath.Join(tmpDir, "payload")
	spec := req.Stream
	if spec == "" {
		spec = "t:0"
	}
	args := append([]string{}, b.global...)
	args = append(args, "-y")
	args = append(args, b.input...)
	args = append(args, "-dump_attachment:"+spec, fileArg(payload), "-i", fileArg(req.Input), "-t", "0", "-f", "null", "-")
	if _, err := c.execRaw(ctx, runSpec{
		mode: modeNormal, output: discardOutput, input: req.Input, extraEnv: b.env, args: args,
	}); err != nil {
		return WriteResult{}, err
	}
	info, statErr := os.Stat(payload)
	if errors.Is(statErr, os.ErrNotExist) {
		return WriteResult{}, &StreamNotFoundError{Reason: "no matching attachment stream found"}
	}
	if statErr != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not inspect extracted attachment"}
	}
	if existingInfo != nil {
		if err := os.Chmod(payload, existingInfo.Mode().Perm()); err != nil {
			return WriteResult{}, &RuntimeError{Reason: "could not set attachment permissions"}
		}
	}
	if err := os.Rename(payload, resolved); err != nil {
		return WriteResult{}, &RuntimeError{Reason: "could not install extracted attachment"}
	}
	return WriteResult{Output: req.Output, SizeBytes: info.Size()}, nil
}
