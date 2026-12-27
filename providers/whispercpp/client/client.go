// Package client runs whisper-cli in a private directory and verifies its output.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

var (
	ErrInput    = errors.New("invalid recording or model")
	ErrPath     = errors.New("invalid output path")
	ErrOccupied = errors.New("occupied destination")
)

type Request struct {
	Audio, Model, Output, Job string
	Dry                       bool
	Manifest                  []byte
}

type Result struct {
	Language string
	Segments int
	Size     int64
	Problem  *contract.Outcome
}

func (r Request) check(out platform.FileOutput) error {
	for _, path := range []string{r.Audio, r.Model} {
		if path == "-" || platform.CheckRegularInput(path) != nil {
			return ErrInput
		}
		if platform.CheckDistinctPaths(path, r.Output) != nil {
			return ErrPath
		}
	}
	if !validModel(r.Model, r.Job == "detect" || r.Job == "translate") || !validAudio(r.Audio) {
		return ErrInput
	}
	if r.Job == "detect" {
		return nil
	}
	if r.Output == "-" {
		return ErrPath
	}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrOccupied
		}
		return ErrPath
	}
	return nil
}

func (r Request) Run(ctx context.Context, call provider.Call) (Result, error) {
	out := platform.FileOutput{Path: r.Output}
	if err := r.check(out); err != nil {
		return Result{}, err
	}
	prog := wrap.Program{Name: "whisper-cli", Manifest: r.Manifest, DiscardStdout: true, Env: map[string]string{"LC_ALL": "C"}}
	if _, problem := wrap.Check(ctx, call, prog); problem != nil || r.Dry {
		return Result{Problem: problem}, nil
	}
	dir, err := os.MkdirTemp("", "whispercpp-")
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	base := filepath.Join(dir, "result")
	prog.Args = []string{"-np", "-m", platform.FileArg(r.Model), "-f", platform.FileArg(r.Audio), "-l", "auto", "-of", base, "-oj"}
	ext := r.Job
	switch r.Job {
	case "detect":
		prog.Args = append(prog.Args, "-dl")
	case "translate":
		prog.Args = append(prog.Args, "-tr", "-otxt")
		ext = "txt"
	case "text":
		prog.Args = append(prog.Args, "-otxt")
		ext = "txt"
	case "json":
	case "srt", "vtt", "lrc", "csv":
		prog.Args = append(prog.Args, "-o"+ext)
	default:
		return Result{}, ErrInput
	}
	ended, problem := wrap.Exec(ctx, call, prog)
	if problem != nil {
		return Result{Problem: problem}, nil
	}
	if ended.Exit != 0 {
		// intake.toml records the model and audio decoder errors of 1.9.5-dev.
		if (ended.Exit == 3 && bytes.Contains(ended.Stderr, []byte("error: failed to initialize whisper context"))) ||
			(ended.Exit == 11 && bytes.Contains(ended.Stderr, []byte("error: failed to read audio file"))) {
			return Result{}, ErrInput
		}
		failed := ended.Failed()
		return Result{Problem: &failed}, nil
	}
	data, err := os.ReadFile(base + ".json")
	if err != nil {
		return Result{}, err
	}
	doc, err := decode(data, r.Job)
	if err != nil {
		return Result{}, err
	}
	result := Result{Language: doc.Result.Language, Segments: len(doc.Transcription)}
	if r.Job == "detect" {
		return result, nil
	}
	result.Size, err = out.Publish(func(path string) error {
		// TMPDIR and the destination can be on different filesystems.
		b, err := os.ReadFile(base + "." + ext)
		if err != nil {
			return err
		}
		return os.WriteFile(path, b, 0o600)
	}, func(reader io.Reader) error {
		b, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		return doc.verify(ext, b, data)
	})
	if errors.Is(err, fs.ErrExist) {
		return Result{}, ErrOccupied
	}
	return result, err
}
