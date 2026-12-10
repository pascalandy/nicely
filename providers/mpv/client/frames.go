package client

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type FrameExtractReq struct {
	Input           string
	OutputDir       string
	Force           bool
	Format          string
	JPEGQuality     *int
	JPEGSourceChrom string
	PNGCompression  *int
	PNGFilter       *int
	WebpLossless    bool
	WebpQuality     *int
	WebpCompression *int
	JXLDistance     *float64
	JXLEffort       *int
	AVIFEncoder     string
	AVIFPixfmt      string
	HighBitDepth    string
	TagColorspace   string
	Tracks          TrackOpts
	Range           RangeOpts
	Filters         FilterOpts
	Common          CommonOpts
}

type FrameExtractResult struct {
	OutputDir  string   `json:"output_dir"`
	Format     string   `json:"format"`
	FrameCount int      `json:"frame_count"`
	Files      []string `json:"files"`
}

func ValidateFrameExtractReq(req FrameExtractReq) (string, []string, error) {
	if err := ValidateInputPath(req.Input, "input"); err != nil {
		return "", nil, err
	}
	if err := ValidateOutputDir(req.OutputDir, "outdir"); err != nil {
		return "", nil, err
	}
	format := req.Format
	if format == "" {
		format = "png"
	}
	if err := validateChoice("format", format, validImageFormats); err != nil {
		return "", nil, err
	}
	for _, yn := range []struct{ name, val string }{
		{"jpeg-source-chroma", req.JPEGSourceChrom},
		{"high-bit-depth", req.HighBitDepth},
		{"tag-colorspace", req.TagColorspace},
	} {
		if err := validateChoice(yn.name, yn.val, []string{"yes", "no"}); err != nil {
			return "", nil, err
		}
	}

	args := []string{"--vo-image-format=" + format}
	if req.JPEGQuality != nil {
		if *req.JPEGQuality < 0 || *req.JPEGQuality > 100 {
			return "", nil, rangeError("jpeg-quality", 0, 100)
		}
		args = append(args, fmt.Sprintf("--vo-image-jpeg-quality=%d", *req.JPEGQuality))
	}
	if req.JPEGSourceChrom != "" {
		args = append(args, "--vo-image-jpeg-source-chroma="+req.JPEGSourceChrom)
	}
	if req.PNGCompression != nil {
		if *req.PNGCompression < 0 || *req.PNGCompression > 9 {
			return "", nil, rangeError("png-compression", 0, 9)
		}
		args = append(args, fmt.Sprintf("--vo-image-png-compression=%d", *req.PNGCompression))
	}
	if req.PNGFilter != nil {
		if *req.PNGFilter < 0 || *req.PNGFilter > 5 {
			return "", nil, rangeError("png-filter", 0, 5)
		}
		args = append(args, fmt.Sprintf("--vo-image-png-filter=%d", *req.PNGFilter))
	}
	if req.WebpLossless {
		args = append(args, "--vo-image-webp-lossless=yes")
	}
	if req.WebpQuality != nil {
		if *req.WebpQuality < 0 || *req.WebpQuality > 100 {
			return "", nil, rangeError("webp-quality", 0, 100)
		}
		args = append(args, fmt.Sprintf("--vo-image-webp-quality=%d", *req.WebpQuality))
	}
	if req.WebpCompression != nil {
		if *req.WebpCompression < 0 || *req.WebpCompression > 6 {
			return "", nil, rangeError("webp-compression", 0, 6)
		}
		args = append(args, fmt.Sprintf("--vo-image-webp-compression=%d", *req.WebpCompression))
	}
	if req.JXLDistance != nil {
		if math.IsNaN(*req.JXLDistance) || math.IsInf(*req.JXLDistance, 0) || *req.JXLDistance < 0 || *req.JXLDistance > 15 {
			return "", nil, rangeError("jxl-distance", 0, 15)
		}
		args = append(args, "--vo-image-jxl-distance="+strconv.FormatFloat(*req.JXLDistance, 'f', -1, 64))
	}
	if req.JXLEffort != nil {
		if *req.JXLEffort < 1 || *req.JXLEffort > 9 {
			return "", nil, rangeError("jxl-effort", 1, 9)
		}
		args = append(args, fmt.Sprintf("--vo-image-jxl-effort=%d", *req.JXLEffort))
	}
	if req.AVIFEncoder != "" {
		args = append(args, "--vo-image-avif-encoder="+req.AVIFEncoder)
	}
	if req.AVIFPixfmt != "" {
		args = append(args, "--vo-image-avif-pixfmt="+req.AVIFPixfmt)
	}
	if req.HighBitDepth != "" {
		args = append(args, "--vo-image-high-bit-depth="+req.HighBitDepth)
	}
	if req.TagColorspace != "" {
		args = append(args, "--vo-image-tag-colorspace="+req.TagColorspace)
	}
	for _, build := range []func() ([]string, error){
		func() ([]string, error) { return BuildCommonArgs(req.Common) },
		func() ([]string, error) { return BuildTrackArgs(req.Tracks) },
		func() ([]string, error) { return BuildRangeArgs(req.Range) },
		func() ([]string, error) { return BuildFilterArgs(req.Filters) },
	} {
		extra, err := build()
		if err != nil {
			return "", nil, err
		}
		args = append(args, extra...)
	}
	return format, args, nil
}

// frameExtension maps mpv --vo-image-format values to the actual filename extension mpv writes.
func frameExtension(format string) string {
	if format == "jpeg" {
		return "jpg"
	}
	return format
}

// MatchesFrameOutput reports whether name matches mpv's 8-digit frame filename for format.
func MatchesFrameOutput(name, format string) bool {
	stem, ok := strings.CutSuffix(name, "."+frameExtension(format))
	if !ok || len(stem) != 8 {
		return false
	}
	for i := range len(stem) {
		if stem[i] < '0' || stem[i] > '9' {
			return false
		}
	}
	return true
}

func (c *Client) ExtractFrames(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	format, optArgs, err := ValidateFrameExtractReq(req)
	if err != nil {
		return FrameExtractResult{}, err
	}
	parent := filepath.Dir(filepath.Clean(req.OutputDir))
	stageDir, err := os.MkdirTemp(parent, ".ncly-mpv-frames-")
	if err != nil {
		return FrameExtractResult{}, &OutputFailedError{Reason: "could not create staged frame directory"}
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	args := append(HeadlessBaseArgs(),
		"--no-audio",
		"--ao=null",
		"--vo=image",
		"--vo-image-outdir="+stageDir,
	)
	args = append(args, optArgs...)
	args = append(args, "--", FileArg(req.Input))

	if _, err := c.invoke(ctx, req.Input, modeFrameExtract, smallOutput, runTimeout, args...); err != nil {
		return FrameExtractResult{}, err
	}
	entries, err := os.ReadDir(stageDir)
	if err != nil {
		return FrameExtractResult{}, &OutputFailedError{Reason: "could not inspect extracted frames"}
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && MatchesFrameOutput(entry.Name(), format) {
			names = append(names, entry.Name())
		}
	}
	// intake.toml: E17 -- mpv --vo=image exits 0 with zero frames when no video frame renders.
	if len(names) == 0 {
		return FrameExtractResult{}, &NoVideoError{Reason: "input produced no video frames"}
	}
	slices.Sort(names)
	files, err := publishFrames(stageDir, req.OutputDir, names, req.Force)
	if err != nil {
		return FrameExtractResult{}, err
	}
	return FrameExtractResult{
		OutputDir:  req.OutputDir,
		Format:     format,
		FrameCount: len(files),
		Files:      files,
	}, nil
}

// ExtractFramesPNG extracts frames in PNG format.
func (c *Client) ExtractFramesPNG(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	req.Format = "png"
	return c.ExtractFrames(ctx, req)
}

// ExtractFramesJPEG extracts frames in JPEG format.
func (c *Client) ExtractFramesJPEG(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	if req.Format == "" {
		req.Format = "jpg"
	}
	return c.ExtractFrames(ctx, req)
}

// ExtractFramesWebP extracts frames in WebP format.
func (c *Client) ExtractFramesWebP(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	req.Format = "webp"
	return c.ExtractFrames(ctx, req)
}

// ExtractFramesJXL extracts frames in JPEG XL format.
func (c *Client) ExtractFramesJXL(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	req.Format = "jxl"
	return c.ExtractFrames(ctx, req)
}

// ExtractFramesAVIF extracts frames in AVIF format.
func (c *Client) ExtractFramesAVIF(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	req.Format = "avif"
	return c.ExtractFrames(ctx, req)
}
