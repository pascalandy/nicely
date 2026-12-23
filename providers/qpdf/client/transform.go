package client

import (
	"context"
	"strconv"
)

type FlattenAnnotationsReq struct {
	Input  string
	Output string
	Mode   string
	Common CommonOpts
}

type RemoveMetadataReq struct {
	Input           string
	Output          string
	RemoveInfo      bool
	RemoveMetadata  bool
	RemoveStructure bool
	Common          CommonOpts
}

type RewriteReq struct {
	Input                       string
	Output                      string
	Empty                       bool
	ReplaceInput                bool
	QDF                         bool
	NormalizeContent            string
	NewlineBeforeEndstream      bool
	CoalesceContents            bool
	CompressStreams             string
	RecompressFlate             bool
	DecodeLevel                 string
	CompressionLevel            *int
	ObjectStreams               string
	StreamData                  string
	NoOriginalObjectIDs         bool
	PreserveUnreferenced        bool
	RemoveUnreferencedResources string
	MinVersion                  string
	ForceVersion                string
	Common                      CommonOpts
}

type OptimizeImagesReq struct {
	Input                   string
	Output                  string
	JPEGQuality             *int
	KeepInlineImages        bool
	OIMinArea               *int
	OIMinHeight             *int
	OIMinWidth              *int
	ExternalizeInlineImages bool
	IIMinBytes              *int
	Common                  CommonOpts
}

func (c *Client) FlattenAnnotations(ctx context.Context, req FlattenAnnotationsReq) (WriteResult, error) {
	if err := ValidateFlattenAnnotations(req.Mode); err != nil {
		return WriteResult{}, err
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, "--flatten-annotations="+req.Mode)
}

func (c *Client) GenerateAppearances(ctx context.Context, req SimpleWriteReq) (WriteResult, error) {
	return c.write(ctx, req, "--generate-appearances")
}

func (c *Client) RemoveAcroform(ctx context.Context, req SimpleWriteReq) (WriteResult, error) {
	return c.write(ctx, req, "--remove-acroform")
}

func (c *Client) RemoveMetadata(ctx context.Context, req RemoveMetadataReq) (WriteResult, error) {
	args := flag(nil, "remove-info", req.RemoveInfo)
	args = flag(args, "remove-metadata", req.RemoveMetadata)
	args = flag(args, "remove-structure", req.RemoveStructure)
	if len(args) == 0 {
		return WriteResult{}, &UsageError{MsgKey: "strip_metadata_empty", Reason: "select at least one kind of metadata to remove"}
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, args...)
}

func (c *Client) Rewrite(ctx context.Context, req RewriteReq) (WriteResult, error) {
	args, err := rewriteArgs(req)
	if err != nil {
		return WriteResult{}, err
	}
	return c.writePDF(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, writeOptions{empty: req.Empty, replace: req.ReplaceInput}, args)
}

func rewriteArgs(req RewriteReq) ([]string, error) {
	if err := ValidateYN("normalize-content", req.NormalizeContent); err != nil {
		return nil, err
	}
	if err := ValidateYN("compress-streams", req.CompressStreams); err != nil {
		return nil, err
	}
	args := flag(nil, "qdf", req.QDF)
	args = flag(args, "newline-before-endstream", req.NewlineBeforeEndstream)
	args = flag(args, "coalesce-contents", req.CoalesceContents)
	args = flag(args, "recompress-flate", req.RecompressFlate)
	args = flag(args, "no-original-object-ids", req.NoOriginalObjectIDs)
	args = flag(args, "preserve-unreferenced", req.PreserveUnreferenced)
	args = valueArg(args, "normalize-content", req.NormalizeContent)
	args = valueArg(args, "compress-streams", req.CompressStreams)
	args = valueArg(args, "min-version", req.MinVersion)
	args = valueArg(args, "force-version", req.ForceVersion)
	for _, option := range []struct {
		name     string
		value    string
		validate func(string) error
	}{
		{"decode-level", req.DecodeLevel, ValidateDecodeLevel},
		{"object-streams", req.ObjectStreams, ValidateObjectStreams},
		{"stream-data", req.StreamData, ValidateStreamData},
		{"remove-unreferenced-resources", req.RemoveUnreferencedResources, ValidateRemoveUnref},
	} {
		if option.value == "" {
			continue
		}
		if err := option.validate(option.value); err != nil {
			return nil, err
		}
		args = valueArg(args, option.name, option.value)
	}
	if req.CompressionLevel != nil {
		if err := ValidateCompressionLevel(*req.CompressionLevel); err != nil {
			return nil, err
		}
		args = valueArg(args, "compression-level", strconv.Itoa(*req.CompressionLevel))
	}
	return args, nil
}

func (c *Client) OptimizeImages(ctx context.Context, req OptimizeImagesReq) (WriteResult, error) {
	args := []string{"--optimize-images"}
	if req.JPEGQuality != nil {
		if err := ValidateJPEGQuality(*req.JPEGQuality); err != nil {
			return WriteResult{}, err
		}
		args = valueArg(args, "jpeg-quality", strconv.Itoa(*req.JPEGQuality))
	}
	args = flag(args, "keep-inline-images", req.KeepInlineImages)
	args = flag(args, "externalize-inline-images", req.ExternalizeInlineImages)
	for _, option := range []struct {
		name  string
		value *int
	}{
		{"oi-min-area", req.OIMinArea},
		{"oi-min-height", req.OIMinHeight},
		{"oi-min-width", req.OIMinWidth},
		{"ii-min-bytes", req.IIMinBytes},
	} {
		var err error
		args, err = nonNegativeArg(args, option.name, option.value)
		if err != nil {
			return WriteResult{}, err
		}
	}
	return c.write(ctx, SimpleWriteReq{Input: req.Input, Output: req.Output, Common: req.Common}, args...)
}
