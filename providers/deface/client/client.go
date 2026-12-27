package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Request names one local source and an unused destination.
type Request struct {
	Input, Output, Style, Replacement, Threshold string
	Boxes, Scores, Audio, Metadata, Dry          bool
}

// Result reports observed media properties. A video has no pixel comparison.
type Result struct {
	Bytes           int64
	Frames, Changed int
	Audio, Metadata bool
}

// Failure distinguishes local refusals from program and cancellation outcomes.
type Failure struct {
	Code    contract.Code
	Problem *contract.Outcome
}

func (f *Failure) Error() string { return string(f.Code) }

func (r Request) args(m media) ([]string, error) {
	style := r.Style
	switch style {
	case "image":
		cover, err := read(r.Replacement)
		if err != nil || cover.picture == nil {
			return nil, errMedia
		}
		style = "img"
	case "blur", "solid", "mosaic", "none":
		if r.Replacement != "" {
			return nil, errMedia
		}
	default:
		return nil, errMedia
	}
	if r.Audio && !m.audio || r.Metadata && len(m.exif) == 0 || r.Boxes && style != "blur" {
		return nil, errMedia
	}
	a := []string{"--replacewith", style}
	if r.Replacement != "" {
		a = append(a, "--replaceimg", platform.FileArg(r.Replacement))
	}
	if r.Threshold != "" {
		t, err := strconv.ParseFloat(r.Threshold, 64)
		if err != nil || !(t >= 0 && t <= 1) {
			return nil, errMedia
		}
		a = append(a, "--thresh", strconv.FormatFloat(t, 'f', -1, 64))
	}
	if r.Boxes {
		a = append(a, "--boxes")
	}
	if r.Scores {
		a = append(a, "--draw-scores")
	}
	if r.Audio {
		a = append(a, "--keep-audio")
	}
	if r.Metadata {
		a = append(a, "--keep-metadata")
	}
	return a, nil
}

func destination(err error) *Failure {
	if errors.Is(err, fs.ErrExist) {
		return &Failure{Code: "DEFACE_EXISTS"}
	}
	return &Failure{Code: "DEFACE_OUTPUT"}
}

// Mask verifies inputs before both modes and checks the private result before publication.
func Mask(ctx context.Context, c provider.Call, manifest []byte, r Request) (Result, *Failure) {
	var result Result
	src, err := read(r.Input)
	if err != nil {
		return result, &Failure{Code: "DEFACE_INPUT"}
	}
	args, err := r.args(src)
	if err != nil {
		return result, &Failure{Code: "DEFACE_INPUT"}
	}
	if filepath.Ext(r.Input) != filepath.Ext(r.Output) || platform.CheckDistinctPaths(r.Input, r.Output) != nil || platform.CheckDistinctPaths(r.Replacement, r.Output) != nil {
		return result, destination(errMedia)
	}
	out := platform.FileOutput{Path: r.Output}
	if err := out.Check(); err != nil {
		return result, destination(err)
	}
	p := wrap.Program{Name: "deface", Manifest: manifest, Input: r.Input, DiscardStdout: true, Env: map[string]string{"LC_ALL": "C", "IMAGEIO_NO_INTERNET": "1", "IMAGEIO_FFMPEG_EXE": ""}}
	if _, problem := wrap.Check(ctx, c, p); problem != nil {
		return result, &Failure{Problem: problem}
	}
	if r.Dry {
		return result, nil
	}
	produce := func(stage string) error {
		p.Args = append(args, "--output", platform.FileArg(stage), "--", platform.FileArg(r.Input))
		ended, problem := wrap.Exec(ctx, c, p)
		if problem != nil {
			return &Failure{Problem: problem}
		}
		if ended.Exit != 0 {
			return errMedia
		}
		return nil
	}
	verify := func(rd io.Reader) error {
		m, err := decode(rd, filepath.Ext(r.Output))
		if err != nil {
			return err
		}
		result.Frames, result.Audio, result.Metadata = m.frames, m.audio, len(m.exif) > 0
		result.Changed, err = src.compare(m, r.Audio, r.Metadata)
		if r.Style == "none" && !r.Scores && result.Changed > 0 {
			return errMedia
		}
		return err
	}
	result.Bytes, err = out.Publish(produce, verify)
	if err == nil {
		return result, nil
	}
	var failure *Failure
	if errors.As(err, &failure) {
		return result, failure
	}
	if errors.Is(err, fs.ErrExist) {
		return result, destination(err)
	}
	return result, &Failure{Code: contract.Runtime}
}
