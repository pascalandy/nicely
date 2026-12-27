package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Result struct {
	Bytes, TextBytes            int
	ArchivePart, MetadataFields int
	Smaller                     bool
	Occupied                    string
	Problem                     *contract.Outcome
}

func destinations(call provider.Call, approved map[string]bool) ([]platform.FileOutput, error) {
	if len(call.Args) != 2 {
		return nil, ErrInvalid
	}
	in, out := call.Args[0], call.Args[1]
	if in == "-" || platform.CheckRegularInput(in) != nil || !strings.EqualFold(filepath.Ext(out), ".pdf") {
		return nil, ErrInvalid
	}
	files := []platform.FileOutput{{Path: out}}
	if side := call.Flags["sidecar"]; side != "" {
		if side == "-" || platform.CheckDistinctPaths(out, side) != nil {
			return nil, ErrInvalid
		}
		files = append(files, platform.FileOutput{Path: side})
	}
	for i := range files {
		if platform.CheckDistinctPaths(in, files[i].Path) != nil {
			return nil, ErrInvalid
		}
		if err := files[i].Check(); err != nil {
			if !errors.Is(err, fs.ErrExist) {
				return nil, ErrInvalid
			}
			if call.Flags["force"] != "true" && !approved[files[i].Path] {
				return files[i : i+1], fs.ErrExist
			}
			files[i].Replace = true
		}
	}
	return files, nil
}

// Process checks the full conversion in private storage even for a dry run.
func Process(ctx context.Context, call provider.Call, manifest []byte, approved map[string]bool) (Result, error) {
	var r Result
	args, err := arguments(call.Flags)
	if err != nil {
		return r, err
	}
	files, err := destinations(call, approved)
	if errors.Is(err, fs.ErrExist) {
		r.Occupied = files[0].Path
	}
	if err != nil {
		return r, err
	}
	checks := make([]func() error, len(files))
	for i, file := range files {
		checks[i] = platform.WatchOutput(file.Path)
	}
	for _, name := range []string{"ocrmypdf", "tesseract", "gs", "unpaper", "pngquant"} {
		if _, problem := wrap.Check(ctx, call, wrap.Program{Name: name, Manifest: manifest}); problem != nil {
			r.Problem = problem
			return r, nil
		}
	}
	if err := checkInput(call.Args[0]); err != nil {
		return r, err
	}
	dir, err := os.MkdirTemp("", "ncly-ocr-")
	if err != nil {
		return r, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	pdf, text := filepath.Join(dir, "out.pdf"), filepath.Join(dir, "out.txt")
	if len(files) == 2 {
		args = append(args, "--sidecar", text)
	}
	args = append(args, platform.FileArg(call.Args[0]), pdf)
	ended, problem := wrap.Exec(ctx, call, wrap.Program{Name: "ocrmypdf", Manifest: manifest, Args: args, Env: map[string]string{"LC_ALL": "C"}})
	if problem != nil {
		r.Problem = problem
		return r, nil
	}
	if ended.Exit != 0 {
		if rejectedInput(ended.Exit, ended.Stderr) {
			return r, ErrInvalid
		}
		return r, errors.New("conversion failed")
	}
	raw, err := os.ReadFile(pdf)
	if err != nil || !validPDF(raw) {
		return r, errors.New("invalid PDF result")
	}
	data := [][]byte{raw}
	r.Bytes = len(raw)
	r.ArchivePart, r.MetadataFields, err = inspectXMP(raw, call.Flags)
	if err != nil {
		return r, err
	}
	if info, statErr := os.Stat(call.Args[0]); statErr == nil {
		r.Smaller = int64(len(raw)) < info.Size()
	}
	if len(files) == 2 {
		txt, err := os.ReadFile(text)
		if err != nil || !utf8.Valid(txt) {
			return r, errors.New("invalid sidecar")
		}
		data = append(data, txt)
		r.TextBytes = len(txt)
	}
	if call.Flags["dry-run"] != "true" {
		for _, check := range checks {
			if check() != nil {
				return r, ErrConflict
			}
		}
	}
	for i, file := range files {
		if file.Replace {
			r.Occupied = file.Path
		}
		if call.Flags["dry-run"] != "true" {
			if err := publish(file, data[i]); err != nil {
				return r, err
			}
		}
	}
	return r, nil
}

func publish(file platform.FileOutput, data []byte) error {
	if len(data) == 0 {
		return publishEmpty(file)
	}
	_, err := file.Publish(func(stage string) error { return os.WriteFile(stage, data, 0o600) }, func(reader io.Reader) error {
		got, err := io.ReadAll(reader)
		if err != nil || !bytes.Equal(got, data) {
			return errors.New("staging mismatch")
		}
		return nil
	})
	if errors.Is(err, fs.ErrExist) || errors.Is(err, platform.ErrOutputChanged) {
		return ErrConflict
	}
	return err
}
