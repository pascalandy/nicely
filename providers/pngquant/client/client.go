// Package client runs pngquant through sdk/wrap, and decodes each result before publication.
package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const maxColors = 256

// Client holds the manifest that declares pngquant.
type Client struct{ Manifest []byte }

// Request describes one conversion. An empty parameter keeps the default of pngquant.
type Request struct {
	Input, Output            string
	Colors                   string
	MinQuality, MaxQuality   string
	Speed, Dither, Posterize string
	Strip, OnlyIfSmaller     bool
	DryRun, Force            bool
}

// Result describes a published image, or the image that a dry run made and dropped.
type Result struct {
	Input, Output             string
	InputBytes, Bytes         int64
	Width, Height, Colors     int
	Metadata, MetadataDropped int
	// Quality is from 0 to 100. It is nil when pngquant measured none.
	Quality   *int
	Overwrite bool
}

// number reads one parameter, or gives fallback for an empty one.
func number(name, value string, low, high, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, fmt.Errorf("%s must be from %d to %d", name, low, high)
	}
	return n, nil
}

// args gives the options of pngquant, then the color limit.
func (r Request) args() ([]string, int, error) {
	colors, e1 := number("colors", r.Colors, 2, maxColors, maxColors)
	low, e2 := number("minimum quality", r.MinQuality, 0, 100, 0)
	high, e3 := number("maximum quality", r.MaxQuality, 0, 100, 100)
	speed, e4 := number("speed", r.Speed, 1, 11, 4)
	bits, e5 := number("posterize", r.Posterize, 0, 4, 0)
	if err := errors.Join(e1, e2, e3, e4, e5); err != nil {
		return nil, 0, err
	}
	if low > high {
		return nil, 0, errors.New("the minimum quality is over the maximum")
	}
	args := []string{"--speed", strconv.Itoa(speed)}
	if r.MinQuality != "" || r.MaxQuality != "" {
		args = append(args, "--quality", fmt.Sprintf("%d-%d", low, high))
	}
	if r.Dither != "" {
		level, err := strconv.ParseFloat(r.Dither, 64)
		if err != nil || !(level >= 0 && level <= 1) {
			return nil, 0, errors.New("dither must be from 0 to 1")
		}
		args = append(args, "--floyd="+strconv.FormatFloat(level, 'f', -1, 64))
	}
	if bits > 0 {
		args = append(args, "--posterize", strconv.Itoa(bits))
	}
	if r.Strip {
		args = append(args, "--strip")
	}
	if r.OnlyIfSmaller {
		args = append(args, "--skip-if-larger")
	}
	return args, colors, nil
}

func (c Client) program(input string, args []string, stdout io.Writer) wrap.Program {
	return wrap.Program{Name: "pngquant", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest, Input: input, Stdout: stdout}
}

func readInput(path string) (picture, int64, error) {
	if err := platform.CheckRegularInput(path); err != nil {
		return picture{}, 0, &InvalidError{Part: "input", Path: path, Cause: err}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return picture{}, 0, &InvalidError{Part: "input", Path: path, Cause: err}
	}
	in, _, err := scan(raw)
	switch {
	case err != nil:
		return picture{}, 0, &InvalidImageError{Path: path}
	case in.animated:
		return picture{}, 0, &AnimatedError{Path: path}
	}
	return in, int64(len(raw)), nil
}

// qualityLine is the line of sources/pngquant-experiments.txt, section Reported quality.
var qualityLine = regexp.MustCompile(`(?m)^  mapped image to new colors\.\.\.MSE=[0-9.]+ \(Q=([0-9]+)\)$`)

// readQuality drops the first line, which repeats the name of the input, because a name can hold any text.
func readQuality(input string, messages []byte) (*int, error) {
	messages = bytes.TrimPrefix(messages, []byte(input+":\n"))
	found := qualityLine.FindAllSubmatch(messages, -1)
	if len(found) == 0 {
		return nil, nil
	}
	n, err := strconv.Atoi(string(found[len(found)-1][1]))
	if err != nil || n > 100 {
		return nil, errors.New("pngquant reported an invalid quality")
	}
	return &n, nil
}

func (res *Result) set(in, out picture) {
	res.Width, res.Height, res.Colors = out.width, out.height, out.colors
	res.Metadata, res.MetadataDropped = out.metadata, max(0, in.metadata-out.metadata)
}

// Compress writes one PNG as a PNG with a palette. A dry run makes the same image in memory,
// so it refuses what a run refuses.
func (c Client) Compress(ctx context.Context, call provider.Call, r Request) (Result, error) {
	in, size, err := readInput(r.Input)
	if err != nil {
		return Result{}, err
	}
	args, colors, err := r.args()
	if err != nil {
		return Result{}, &InvalidError{Part: "settings", Cause: err}
	}
	if ext := filepath.Ext(r.Output); ext != "" && !strings.EqualFold(ext, ".png") {
		return Result{}, &InvalidError{Part: "output", Path: r.Output, Cause: errors.New("the result is a PNG")}
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return Result{}, &InvalidError{Part: "output", Path: r.Output, Cause: err}
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Result{}, mapOutput(r.Output, err)
		}
		return Result{}, &InvalidError{Part: "output", Path: r.Output, Cause: err}
	}
	res := Result{Input: r.Input, Output: r.Output, InputBytes: size}
	if _, err := os.Lstat(r.Output); err == nil {
		res.Overwrite = true
	}
	run := func(stdout io.Writer, output ...string) ([]byte, error) {
		words := append(append(append([]string{}, args...), output...), strconv.Itoa(colors), "--", platform.FileArg(r.Input))
		ended, problem := wrap.Exec(ctx, call, c.program(r.Input, words, stdout))
		if problem != nil {
			return nil, &WrapError{Outcome: *problem}
		}
		return ended.Stdout, mapExit(r.Input, ended.Exit)
	}
	if r.DryRun {
		// pngquant writes its messages on stdout too, so --verbose would damage this image.
		var made bytes.Buffer
		if _, err := run(&made, "--output", "-"); err != nil {
			return Result{}, err
		}
		image, err := r.check(made.Bytes(), in, colors)
		if err != nil {
			return Result{}, err
		}
		res.Bytes = int64(made.Len())
		res.set(in, image)
		return res, nil
	}
	res.Bytes, err = out.Publish(func(stage string) error {
		messages, err := run(nil, "--verbose", "--output", platform.FileArg(stage))
		if err != nil {
			return err
		}
		res.Quality, err = readQuality(platform.FileArg(r.Input), messages)
		return err
	}, func(content io.Reader) error {
		raw, err := io.ReadAll(content)
		if err != nil {
			return err
		}
		image, err := r.check(raw, in, colors)
		res.set(in, image)
		return err
	})
	if err != nil {
		return Result{}, mapOutput(r.Output, err)
	}
	return res, nil
}
