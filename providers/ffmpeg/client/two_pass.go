package client

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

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
	if err := req.Validate(); err != nil {
		return WriteResult{}, err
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
	pass1Common := req.Common
	pass1Common.ReportFile = ""
	b, err := buildCommonArgs(pass1Common)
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
		mode: modeNormal, output: discardOutput, unbounded: true, input: req.Input, extraEnv: b.env, args: pass1,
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

// PassLogFiles returns expected and existing pass-log paths for prefix across codecs.
func PassLogFiles(prefix string) []string {
	if prefix == "" {
		return nil
	}
	paths := []string{
		prefix + "-0.log",
		prefix + "-0.log.mbtree",
		prefix + "-0.log.cutree",
	}
	dir, base := filepath.Split(prefix)
	if base == "" {
		return paths
	}
	lookup := dir
	if lookup == "" {
		lookup = "."
	}
	entries, err := os.ReadDir(lookup)
	if err != nil {
		return paths
	}
	for _, entry := range entries {
		name := entry.Name()
		rest, ok := strings.CutPrefix(name, base+"-")
		if !ok {
			continue
		}
		if _, _, hasLog := strings.Cut(rest, ".log"); !hasLog {
			continue
		}
		candidate := dir + name
		if !slices.Contains(paths, candidate) {
			paths = append(paths, candidate)
		}
	}
	return paths
}
