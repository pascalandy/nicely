// Package client plans and runs one local ffsubsync operation.
package client

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

var ErrInput = errors.New("invalid local input")

type Request struct {
	Kind, Reference, Input string
	Seconds                float64
	Output                 platform.FileOutput
}

func Plan(c provider.Call) (Request, error) {
	r := Request{Kind: strings.TrimPrefix(c.Path, "ffsubsync ")}
	a := c.Args
	if len(a) < 2 {
		return r, os.ErrInvalid
	}
	r.Reference = a[0]
	r.Output.Path = a[len(a)-1]
	ext := ".srt"
	switch r.Kind {
	case "overwrite":
		r.Input = r.Output.Path
	case "sync", "merge", "test-case":
		if len(a) != 3 {
			return r, os.ErrInvalid
		}
		r.Input = a[1]
		if r.Kind == "test-case" {
			ext = ".tar.gz"
		}
	case "offset":
		r.Input, r.Reference = a[0], ""
		v, err := strconv.ParseFloat(c.Flags["seconds"], 64)
		if err != nil || math.IsNaN(v) || v == 0 || math.Abs(v) > 86400 {
			return r, os.ErrInvalid
		}
		r.Seconds = v
	case "auto-detect":
		r.Input = strings.TrimSuffix(a[0], filepath.Ext(a[0])) + ".srt"
	case "serialize":
		ext = ".npz"
	case "extract":
	default:
		return r, os.ErrInvalid
	}
	if !strings.HasSuffix(strings.ToLower(r.Output.Path), ext) || r.Output.Path == "-" {
		return r, os.ErrInvalid
	}
	if r.Kind != "offset" {
		if platform.CheckRegularInput(r.Reference) != nil {
			return r, ErrInput
		}
		if platform.CheckDistinctPaths(r.Reference, r.Output.Path) != nil {
			return r, os.ErrInvalid
		}
		switch strings.ToLower(filepath.Ext(r.Reference)) {
		case ".srt":
			if r.Kind == "extract" || r.Kind == "auto-detect" || !validFile(r.Reference) {
				return r, ErrInput
			}
		case ".wav", ".mkv", ".mp4", ".webm", ".mka", ".flac", ".mp3", ".mov", ".avi", ".m4a":
			if r.Kind == "merge" || !mediaHeader(r.Reference) {
				return r, ErrInput
			}
		case ".npz":
			if r.Kind != "sync" && r.Kind != "overwrite" || !validCache(r.Reference) {
				return r, ErrInput
			}
		default:
			return r, ErrInput
		}
	}
	if r.Input != "" {
		if !strings.EqualFold(filepath.Ext(r.Input), ".srt") || platform.CheckRegularInput(r.Input) != nil || !validFile(r.Input) {
			return r, ErrInput
		}
		if r.Kind != "overwrite" && platform.CheckDistinctPaths(r.Input, r.Output.Path) != nil {
			return r, os.ErrInvalid
		}
	}
	_, err := os.Lstat(r.Output.Path)
	r.Output.Replace = err == nil
	if r.Output.Check() != nil {
		return r, os.ErrInvalid
	}
	return r, nil
}
