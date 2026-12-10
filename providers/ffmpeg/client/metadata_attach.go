package client

import (
	"context"
	"strconv"
	"strings"
)

// MetadataSetReq configures container, stream, display, HDR, and timecode metadata.
type MetadataSetReq struct {
	Input              string
	Output             string
	Tags               []string
	StreamTags         []string
	KeepMetadata       []string
	KeepStreamMetadata []string
	MapMetadata        string
	MapChapters        string
	Dispositions       []string
	Timestamp          string
	DisplayRotation    *float64
	DisplayHFlip       bool
	DisplayVFlip       bool
	Stereo3D           string
	MasteringDisplay   string
	ContentLight       string
	Timecode           string
	FrameRate          string
	Size               string
	StreamCopy         bool
	Common             CommonOpts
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
	if err := req.Validate(); err != nil {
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
	for _, st := range req.StreamTags {
		spec, pair, ok := strings.Cut(st, "=")
		if !ok || spec == "" || pair == "" {
			return WriteResult{}, &UsageError{Name: "stream-tag", HintKey: "stream_spec", Reason: "stream-tag must be stream=key=value"}
		}
		if k, _, hasEq := strings.Cut(pair, "="); !hasEq || k == "" {
			return WriteResult{}, &UsageError{Name: "stream-tag", HintKey: "stream_spec", Reason: "stream-tag must be stream=key=value"}
		}
		outArgs = append(outArgs, "-metadata:s:"+spec, pair)
	}
	for _, keep := range req.KeepMetadata {
		outArgs = append(outArgs, "-keep_metadata:g", keep)
	}
	for _, ks := range req.KeepStreamMetadata {
		spec, key, ok := strings.Cut(ks, "=")
		if !ok || spec == "" || key == "" {
			return WriteResult{}, &UsageError{Name: "keep-stream-metadata", HintKey: "stream_spec", Reason: "keep-stream-metadata must be stream=key"}
		}
		outArgs = append(outArgs, "-keep_metadata:s:"+spec, key)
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
