// Package client runs LAME through sdk/wrap and publishes verified media files.
package client

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type (
	Client  struct{ Manifest []byte }
	Request struct {
		Input, Output    string
		Decode           bool
		Quality, Bitrate string
		DryRun, Force    bool
	}
)

type Result struct {
	Input, Output string
	Bytes         int64
}
type WrapError struct{ Outcome contract.Outcome }

func (e *WrapError) Error() string { return "LAME prerequisite or process failure" }

type ConflictError struct{ Path string }

func (e *ConflictError) Error() string { return "output already exists or changed: " + e.Path }

type InvalidMediaError struct{ Path string }

func (e *InvalidMediaError) Error() string { return "LAME could not initialize input: " + e.Path }

type InvalidError struct{ Cause error }

func (e *InvalidError) Error() string { return e.Cause.Error() }

func (c Client) program(input string, args []string, out io.Writer) wrap.Program {
	return wrap.Program{Name: "lame", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest, Input: input, Stdout: out}
}

func (c Client) run(ctx context.Context, call provider.Call, input string, args []string, out io.Writer) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args, out))
	if problem != nil {
		return wrap.Ended{}, &WrapError{Outcome: *problem}
	}
	return ended, nil
}

func (c Client) Convert(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if !r.Decode && r.Quality != "" && r.Bitrate != "" {
		return Result{}, &InvalidError{fmt.Errorf("quality and bitrate cannot be combined")}
	}
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return Result{}, &InvalidError{err}
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return Result{}, &InvalidError{err}
	}
	if r.Quality != "" {
		n, e := strconv.ParseFloat(r.Quality, 64)
		if e != nil || n < 0 || n > 9.999 {
			return Result{}, &InvalidError{fmt.Errorf("quality must be between 0 and 9.999")}
		}
	}
	if r.Bitrate != "" {
		n, e := strconv.Atoi(r.Bitrate)
		if e != nil || n < 8 || n > 320 {
			return Result{}, &InvalidError{fmt.Errorf("bitrate must be between 8 and 320")}
		}
	}
	input := platform.FileArg(r.Input)
	if r.Output == "" {
		return Result{}, &InvalidError{fmt.Errorf("output is required")}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Result{}, &ConflictError{r.Output}
		}
		return Result{}, &InvalidError{err}
	}
	if _, problem := wrap.Check(ctx, call, c.program(r.Input, nil, nil)); problem != nil {
		return Result{}, &WrapError{Outcome: *problem}
	}
	if r.DryRun {
		return Result{Input: r.Input, Output: r.Output}, nil
	}
	args := []string{"--quiet"}
	if r.Decode {
		args = append(args, "--decode")
	} else if r.Quality != "" {
		args = append(args, "-V", r.Quality)
	} else if r.Bitrate != "" {
		args = append(args, "-b", r.Bitrate)
	}
	args = append(args, input)
	produce := func(stage string) error {
		a := append(append([]string{}, args...), "-")
		ended, problem, err := wrap.StreamFile(ctx, call, c.program(r.Input, a, nil), stage)
		if problem != nil {
			return &WrapError{Outcome: *problem}
		}
		if err != nil {
			return err
		}
		if ended.Exit != 0 {
			if strings.Contains(string(ended.Stderr), "Can't init infile") {
				return &InvalidMediaError{Path: r.Input}
			}
			return fmt.Errorf("LAME exited %d: %s", ended.Exit, strings.TrimSpace(string(ended.Stderr)))
		}
		if r.Decode {
			f, err := os.OpenFile(stage, os.O_RDWR, 0)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			info, err := f.Stat()
			if err != nil {
				return err
			}
			if info.Size() < 44 || info.Size()-8 > int64(^uint32(0)) {
				return fmt.Errorf("invalid WAV size")
			}
			var sizes [4]byte
			binary.LittleEndian.PutUint32(sizes[:], uint32(info.Size()-8))
			if _, err := f.WriteAt(sizes[:], 4); err != nil {
				return err
			}
			binary.LittleEndian.PutUint32(sizes[:], uint32(info.Size()-44))
			if _, err := f.WriteAt(sizes[:], 40); err != nil {
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
		return nil
	}
	verify := func(rd io.Reader) error {
		head := make([]byte, 44)
		n, err := io.ReadFull(rd, head)
		if err != nil || n < 4 {
			return fmt.Errorf("incomplete audio output")
		}
		if r.Decode {
			if n != len(head) || string(head[:4]) != "RIFF" || string(head[8:12]) != "WAVE" || string(head[36:40]) != "data" {
				return fmt.Errorf("invalid WAV output")
			}
		} else if string(head[:3]) != "ID3" && (head[0] != 0xff || head[1]&0xe0 != 0xe0) {
			return fmt.Errorf("invalid MP3 output")
		}
		next, err := io.Copy(io.Discard, rd)
		if err != nil {
			return err
		}
		total := int64(n) + next
		if r.Decode && (int64(binary.LittleEndian.Uint32(head[4:8])) != total-8 || int64(binary.LittleEndian.Uint32(head[40:44])) != total-44) {
			return fmt.Errorf("inconsistent WAV lengths")
		}
		return nil
	}
	size, err := out.Publish(produce, verify)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Result{}, &ConflictError{r.Output}
		}
		return Result{}, err
	}
	return Result{Input: r.Input, Output: r.Output, Bytes: size}, nil
}

type Genre struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

func (c Client) Genres(ctx context.Context, call provider.Call) ([]Genre, error) {
	ended, err := c.run(ctx, call, "", []string{"--genre-list"}, nil)
	if err != nil {
		return nil, err
	}
	if ended.Exit != 0 {
		return nil, fmt.Errorf("LAME genre list failed")
	}
	lines := strings.Split(strings.TrimSpace(string(ended.Stderr)), "\n")
	out := make([]Genre, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("malformed genre list")
		}
		id, e := strconv.Atoi(fields[0])
		if e != nil {
			return nil, fmt.Errorf("malformed genre id")
		}
		out = append(out, Genre{ID: id, Name: strings.Join(fields[1:], " ")})
	}
	return out, nil
}
