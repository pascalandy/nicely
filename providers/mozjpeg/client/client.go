// Package client runs MozJPEG on local files and verifies staged JPEGs.
package client

import (
	"bytes"
	"context"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client carries the program requirements for direct calls.
type Client struct{ Manifest []byte }

// Request describes one encoding or coefficient transformation.
type Request struct {
	Input, Output, Verb, Value, Quality string
	Force, DryRun                       bool
}

// Result reports the planned paths or the published byte count.
type Result struct {
	Input, Output string
	Overwrite     bool
	Bytes         int64
	CRC32         uint32
}

var region = regexp.MustCompile(`^([1-9][0-9]{0,4})x([1-9][0-9]{0,4})\+([0-9]{1,5})\+([0-9]{1,5})$`)

func (r Request) options() ([]string, error) {
	invalid := &InvalidError{errors.New("invalid transform")}
	switch r.Verb {
	case "encode":
		q := 75
		if r.Quality != "" {
			n, err := strconv.Atoi(r.Quality)
			if err != nil || n < 0 || n > 100 {
				return nil, invalid
			}
			q = n
		}
		return []string{"-quality", strconv.Itoa(q)}, nil
	case "optimize":
		return []string{"-copy", "none", "-optimize", "-progressive"}, nil
	case "rotate":
		if r.Value != "90" && r.Value != "180" && r.Value != "270" {
			return nil, invalid
		}
	case "flip":
		if r.Value != "horizontal" && r.Value != "vertical" {
			return nil, invalid
		}
	case "transpose":
		return []string{"-transpose", "-perfect"}, nil
	case "grayscale":
		return []string{"-grayscale"}, nil
	case "crop", "wipe":
		match := region.FindStringSubmatch(r.Value)
		if match == nil {
			return nil, invalid
		}
		var v [4]int
		for i, s := range match[1:] {
			v[i], _ = strconv.Atoi(s)
		}
		f, err := os.Open(r.Input)
		if err != nil {
			return nil, &InvalidError{err}
		}
		defer func() { _ = f.Close() }()
		cfg, err := jpeg.DecodeConfig(f)
		if err != nil {
			return nil, &InvalidMediaError{r.Input}
		}
		// Avoid jpegtran silently rounding a rectangle to adjacent blocks.
		if v[0]+v[2] > cfg.Width || v[1]+v[3] > cfg.Height || v[2]%16 != 0 || v[3]%16 != 0 {
			return nil, invalid
		}
		if r.Verb == "wipe" && ((v[0]%16 != 0 && v[0]+v[2] != cfg.Width) || (v[1]%16 != 0 && v[1]+v[3] != cfg.Height)) {
			return nil, invalid
		}
		return []string{"-" + r.Verb, r.Value}, nil
	default:
		return nil, invalid
	}
	return []string{"-" + r.Verb, r.Value, "-perfect"}, nil
}

// Write checks paths and the program identity before producing any output.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	res := Result{Input: r.Input, Output: r.Output}
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return res, &InvalidError{err}
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return res, &InvalidError{err}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) && !r.Force {
			return res, mapOutput(r.Output, err)
		}
		return res, &InvalidError{err}
	}
	_, err := os.Lstat(r.Output)
	res.Overwrite = r.Force && err == nil
	name := "jpegtran"
	if r.Verb == "encode" {
		name = "cjpeg"
	}
	p := wrap.Program{Name: name, Manifest: c.Manifest, Input: r.Input, Args: []string{"-version"}, Env: map[string]string{"LC_ALL": "C"}}
	if _, problem := wrap.Check(ctx, call, p); problem != nil {
		return res, &WrapError{*problem}
	}
	probe, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return res, &WrapError{*problem}
	}
	if probe.Exit != 0 || (!bytes.HasPrefix(probe.Stdout, []byte("mozjpeg version ")) && !bytes.HasPrefix(probe.Stderr, []byte("mozjpeg version "))) {
		return res, &WrongProgramError{}
	}
	args, err := r.options()
	if err != nil {
		return res, err
	}
	var src image.Image
	var bounds image.Rectangle
	run := func(stage string) error {
		p.Args = append([]string{"-strict"}, args...)
		p.DiscardStdout = stage == ""
		if stage != "" {
			p.Args = append(p.Args, "-outfile", platform.FileArg(stage))
		}
		p.Args = append(p.Args, platform.FileArg(r.Input))
		ended, problem := wrap.Exec(ctx, call, p)
		if problem != nil {
			return &WrapError{*problem}
		}
		if ended.Exit != 0 {
			return mapStderr(r.Input, ended.Stderr)
		}
		bounds, src, err = r.source()
		if err != nil {
			return err
		}
		if r.Verb == "optimize" && stage != "" {
			return keepSmaller(r.Input, stage)
		}
		return nil
	}
	if r.DryRun {
		return res, run("")
	}
	res.Bytes, err = out.Publish(run, func(reader io.Reader) error {
		hash := crc32.NewIEEE()
		img, err := decodeJPEG(io.TeeReader(reader, hash))
		if err != nil {
			return err
		}
		res.CRC32 = hash.Sum32()
		return r.verify(src, bounds, img)
	})
	if err != nil {
		return res, mapOutput(r.Output, err)
	}
	return res, nil
}

// WrongProgramError distinguishes namesakes with a different version banner.
type WrongProgramError struct{}

func (*WrongProgramError) Error() string { return "expected MozJPEG" }

func keepSmaller(input, stage string) error {
	src, err := os.Open(input)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	before, err := src.Stat()
	if err != nil {
		return err
	}
	after, err := os.Stat(stage)
	if err != nil || after.Size() < before.Size() {
		return err
	}
	dst, err := os.OpenFile(stage, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}
