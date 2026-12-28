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

	"github.com/pascalandy/nicely/sdk/platform"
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

// ExistingFrames returns occupied names for an explicit frame limit.
func ExistingFrames(dir, format string, count int) ([]string, error) {
	return platform.ExistingFrames(dir, "", "."+frameExtension(format), 8, count)
}

// ListedFrame matches a generated name using the output folder's spelling rules.
func ListedFrame(dir, name, format string) bool {
	return platform.MatchesGenerated(dir, name, "", "."+frameExtension(format), func(s string) bool { return MatchesFrameOutput(s, format) })
}

func (c *Client) ExtractFrames(ctx context.Context, req FrameExtractReq) (FrameExtractResult, error) {
	format, optArgs, err := ValidateFrameExtractReq(req)
	if err != nil {
		return FrameExtractResult{}, err
	}
	outDir, resolveErr := filepath.EvalSymlinks(req.OutputDir)
	if resolveErr != nil {
		dir, name := filepath.Split(strings.TrimRight(req.OutputDir, "/"))
		if dir == "" {
			dir = "."
		}
		parent, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return FrameExtractResult{}, &OutputFailedError{Reason: "could not resolve frame directory"}
		}
		outDir = filepath.Join(parent, name)
	}
	before, err := platform.OutputEntries(outDir)
	if err != nil {
		return FrameExtractResult{}, &OutputFailedError{Reason: "could not inspect frame directory"}
	}
	parent := outDir
	if before == nil {
		parent = filepath.Dir(outDir)
	}
	stageDir, err := os.MkdirTemp(parent, ".ncly-mpv-frames-")
	if err != nil {
		return FrameExtractResult{}, &OutputFailedError{Reason: "could not create staged frame directory"}
	}
	defer platform.CleanupStage(ctx, stageDir)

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
			if err := ValidateDistinctPaths(req.Input, filepath.Join(outDir, entry.Name()), "outdir"); err != nil {
				return FrameExtractResult{}, err
			}
			names = append(names, entry.Name())
		}
	}
	// intake.toml: frame-extraction experiment (--vo=image with audio-only or --frames=0 exits 0 with zero frames).
	if len(names) == 0 {
		return FrameExtractResult{}, &NoVideoError{Reason: "input produced no video frames"}
	}
	slices.Sort(names)
	files, err := publishFrames(ctx, stageDir, outDir, names, req.Force, before)
	if err != nil {
		return FrameExtractResult{}, err
	}
	// Keep the caller's directory in the answer even when the stage used its physical path.
	for i, name := range names {
		files[i] = strings.TrimRight(req.OutputDir, "/") + "/" + name
	}
	return FrameExtractResult{
		OutputDir:  req.OutputDir,
		Format:     format,
		FrameCount: len(files),
		Files:      files,
	}, nil
}
