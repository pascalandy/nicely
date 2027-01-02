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

var (
	ErrMedia   = errors.New("media integrity or audio decode failed")
	ErrResult  = errors.New("subtitle result differs from source")
	ErrSibling = errors.New("expected one sibling")
)

type Request struct {
	Media                  bool
	input, reference       []cue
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
		if err != nil || math.IsNaN(v) || math.Abs(v) < 0.001 || math.Abs(v) > 86400 {
			return r, os.ErrInvalid
		}
		r.Seconds = v
	case "auto-detect":
		var err error
		r.Input, err = sibling(a[0])
		if err != nil {
			return r, err
		}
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
			r.reference = readCues(r.Reference)
			if r.Kind == "extract" || r.Kind == "auto-detect" || len(r.reference) == 0 {
				return r, ErrInput
			}
		case ".wav", ".mkv", ".mp4", ".webm", ".mka", ".flac", ".mp3", ".mov", ".avi", ".m4a":
			r.Media = true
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
	if r.Kind != "extract" && r.Kind != "serialize" {
		if !strings.EqualFold(filepath.Ext(r.Input), ".srt") || platform.CheckRegularInput(r.Input) != nil {
			return r, ErrInput
		}
		r.input = readCues(r.Input)
		if len(r.input) == 0 {
			return r, ErrInput
		}
		for _, item := range r.input {
			if item.start+offsetMillis(r.Seconds) < 0 {
				return r, ErrInput
			}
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

func sibling(path string) (string, error) {
	dir, name := filepath.Split(path)
	prefix := strings.TrimSuffix(name, filepath.Ext(name)) + "."
	folder := dir
	if folder == "" {
		folder = "."
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return "", ErrSibling
	}
	var match string
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() && strings.HasPrefix(n, prefix) && strings.EqualFold(filepath.Ext(n), ".srt") {
			if match != "" {
				return "", ErrSibling
			}
			match = dir + n
		}
	}
	if match == "" {
		return "", ErrSibling
	}
	return match, nil
}
