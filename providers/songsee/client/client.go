// Package client runs songsee through sdk/wrap, and refuses what songsee draws in part or in error with exit 0.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares songsee.
type Client struct{ Manifest []byte }

// Request describes one image of one audio file.
type Request struct {
	Options
	Input, Output string
	DryRun, Force bool
}

// Result describes the published image, or the plan of a dry run.
type Result struct {
	Bytes  int64
	Format string
	Layout
	// SampleRate and Length describe the whole audio file. Samples counts the drawn part.
	SampleRate, Length, Samples int
	Brightness                  float64
	Blank, Replaces             bool
}

// audio holds what songsee reports about the samples that it read and drew.
type audio struct{ samples, rate, drawn int }

// The probe draws the smallest loudness curve. It reads each sample once, and songsee refuses NaN and infinity there.
var probe = []string{"--viz=loudness", "--window=64", "--hop=64", "--width=64", "--height=64", "--format=png"}

// program sends the image to standard output. ffmpeg never starts, because /dev/null replaces its path.
func (c Client) program(args []string, input string) wrap.Program {
	args = append(append([]string{}, args...), "--ffmpeg=/dev/null", "--quiet", "--verbose", "--output=-", platform.FileArg(input))
	return wrap.Program{Name: "songsee", Args: args, Manifest: c.Manifest}
}

func (c Client) run(ctx context.Context, call provider.Call, args []string, input string) ([]byte, audio, error) {
	var out bytes.Buffer
	p := c.program(args, input)
	p.Stdout = &out
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, audio{}, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return nil, audio{}, mapStderr(input, ended.Stderr)
	}
	a, err := parseReport(string(ended.Stderr))
	return out.Bytes(), a, err
}

// parseReport reads the last lines of --verbose. A path in an earlier line can hold any text.
func parseReport(stderr string) (audio, error) {
	var a audio
	var start, length float64
	lines := strings.Split(strings.TrimSuffix(stderr, "\n"), "\n")
	last := lines[len(lines)-1]
	cut := false
	if n, _ := fmt.Sscanf(last, "slice: %fs + %fs => %d samples", &start, &length, &a.drawn); n == 3 && len(lines) > 1 {
		cut, last = true, lines[len(lines)-2]
	}
	if n, _ := fmt.Sscanf(last, "decoded: %d samples @ %d Hz", &a.samples, &a.rate); n != 2 || a.samples < 1 || a.rate < 1 {
		return a, errors.New("unknown report of songsee")
	}
	if !cut {
		a.drawn = a.samples
	}
	if a.drawn < 1 || a.drawn > a.samples {
		return a, errors.New("unknown slice of songsee")
	}
	return a, nil
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

func (r Request) prepare() (settings, error) {
	if err := platform.CheckRegularInput(r.Input); err != nil {
		return settings{}, usage("input", "%s", err)
	}
	s, err := r.Options.prepare(r.Output)
	if err != nil {
		return s, err
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return s, usage("output", "%s", err)
	}
	var exists *OverwriteRequiredError
	if err := mapOutput(r.Output, r.output().Check()); errors.As(err, &exists) {
		return s, err
	} else if err != nil {
		return s, usage("output", "%s", err)
	}
	return s, nil
}

// measure counts the samples of the file, and refuses an MP3 file that songsee reads only in part.
func (c Client) measure(ctx context.Context, call provider.Call, input string) (audio, error) {
	expected, err := inspect(input)
	if err != nil {
		return audio{}, err
	}
	_, a, err := c.run(ctx, call, probe, input)
	if err == nil && expected >= 0 && expected != a.samples {
		err = &AudioError{input, "damaged"}
	}
	return a, err
}

// image checks the audio, draws it once, and checks the image.
func (c Client) image(ctx context.Context, call provider.Call, input string, s settings) (Result, []byte, error) {
	if _, problem := wrap.Check(ctx, call, c.program(nil, input)); problem != nil {
		return Result{}, nil, &WrapError{*problem}
	}
	source, err := c.measure(ctx, call, input)
	if err != nil {
		return Result{}, nil, err
	}
	drawn, err := s.fit(source)
	if err != nil {
		return Result{}, nil, err
	}
	raw, a, err := c.run(ctx, call, s.args, input)
	if err != nil {
		return Result{}, nil, err
	}
	if a != (audio{source.samples, source.rate, drawn}) {
		return Result{}, nil, errors.New("songsee read another part of the audio")
	}
	res := Result{Format: s.format, Layout: s.Layout, SampleRate: source.rate, Length: source.samples, Samples: drawn}
	res.Brightness, res.Blank, err = checkImage(raw, s.format, s.Width, s.Height)
	return res, raw, err
}

// Draw makes one image file. A dry run makes and checks the same image in memory.
func (c Client) Draw(ctx context.Context, call provider.Call, r Request) (Result, error) {
	s, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if r.DryRun {
		_, missing := os.Lstat(r.Output)
		res, _, err := c.image(ctx, call, r.Input, s)
		res.Replaces = missing == nil
		return res, err
	}
	// songsee runs inside Publish, which then sees every change of the output since its start.
	var res Result
	var raw []byte
	size, err := r.output().Publish(func(stage string) error {
		var err error
		if res, raw, err = c.image(ctx, call, r.Input, s); err != nil {
			return err
		}
		return os.WriteFile(stage, raw, 0o600)
	}, func(saved io.Reader) error {
		got, err := io.ReadAll(saved)
		if err == nil && !bytes.Equal(got, raw) {
			err = errors.New("the saved file differs from the image")
		}
		return err
	})
	res.Bytes = size
	return res, mapOutput(r.Output, err)
}
