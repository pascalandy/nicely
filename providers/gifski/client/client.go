// Package client runs gifski through sdk/wrap, and decodes each GIF before its publication.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// stderrLimit keeps the last line of gifski after the many reports that FFmpeg can make on a damaged video.
const stderrLimit = 16_000_000

// Client holds the manifest that declares gifski.
type Client struct{ Manifest []byte }

// Request describes one GIF. Flags holds the flags as the caller wrote them.
type Request struct {
	Output string
	Inputs []string
	Flags  map[string]string
	// Video tells that the single input is a video, and not an image.
	Video, DryRun, Force bool
}

// Result describes the published GIF, or the GIF that a dry run made and dropped.
type Result struct {
	Facts
	Bytes    int64
	Replaces bool
}

func (c Client) program(args []string) wrap.Program {
	return wrap.Program{
		Name: "gifski", Args: args, Manifest: c.Manifest, DiscardStdout: true, OutputLimit: stderrLimit,
		Env: map[string]string{"LC_ALL": "C", "AV_LOG_FORCE_COLOR": "", "AV_LOG_FORCE_NOCOLOR": "1", "RUST_BACKTRACE": "0"},
	}
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

// checkPaths gives an OverwriteRequiredError last, because the caller needs it only for a valid call.
func (r Request) checkPaths() error {
	switch {
	case r.Video && len(r.Inputs) != 1:
		return invalid("input", "no video is given")
	case !r.Video && len(r.Inputs) < 2:
		return invalid("images", "an animation needs 2 images or more")
	case !strings.EqualFold(filepath.Ext(r.Output), ".gif"):
		return invalid("extension", "the output does not end in .gif")
	}
	for _, path := range r.Inputs {
		if err := platform.CheckRegularInput(path); err != nil {
			return invalid("input", "%s", err)
		}
		if r.Video {
			info, err := os.Stat(path)
			if err != nil {
				return invalid("input", "%s", err)
			}
			if info.Size() == 0 {
				return &InputError{Code: CodeVideoInvalid, Path: path}
			}
		}
		if err := platform.CheckDistinctPaths(path, r.Output); err != nil {
			return invalid("output", "%s", err)
		}
	}
	err := mapOutput(r.Output, r.output().Check())
	var exists *OverwriteRequiredError
	if err != nil && !errors.As(err, &exists) {
		return invalid("output", "%s", err)
	}
	return err
}

// plan holds what the GIF must match. source holds the size of the images, or the facts of a video.
type plan struct {
	settings
	source video
}

// read inspects the inputs.
func (c Client) read(ctx context.Context, call provider.Call, r Request, p *plan) error {
	var err error
	switch {
	case !r.Video:
		p.source.width, p.source.height, err = r.checkImages()
	case isY4M(r.Inputs[0]):
		p.source.width, p.source.height, err = r.checkY4M()
	case isGIF(r.Inputs[0]):
		p.source.width, p.source.height, err = r.checkGIF()
	default:
		p.source, err = c.inspect(ctx, call, r.Inputs[0])
	}
	switch s := p.source; {
	case err != nil:
		return err
	case s.rotated:
		return &InputError{Code: CodeVideoRotated, Path: r.Inputs[0]}
	case p.height == 0 && p.width > 0 && s.width > p.width && s.height*p.width < s.width,
		p.width == 0 && p.height > 0 && s.height > p.height && s.width*p.height < s.height:
		return invalid("small", "a picture of %d x %d has no pixel left at that size", s.width, s.height)
	}
	return nil
}

// Write makes one GIF. A dry run makes and checks the same GIF in a private temporary folder.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	checkDestination := platform.WatchOutput(r.Output)
	if _, problem := wrap.Check(ctx, call, c.program(nil)); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	if r.Video {
		if _, problem := wrap.Check(ctx, call, c.probe()); problem != nil {
			return Result{}, &WrapError{*problem}
		}
	}
	occupied := r.checkPaths()
	if !errors.As(occupied, new(*OverwriteRequiredError)) && occupied != nil {
		return Result{}, occupied
	}
	var p plan
	var err error
	if p.settings, err = r.settings(); err != nil {
		return Result{}, err
	}
	if occupied != nil {
		// A damaged input comes before the question about the output.
		if err := c.read(ctx, call, r, &p); err != nil {
			return Result{}, err
		}
		return Result{}, occupied
	}
	var res Result
	if _, err := os.Lstat(r.Output); err == nil {
		res.Replaces = true
	}
	// The inspection can take long, so it runs inside the publication, which sees a late change of the output.
	produce := func(stage string) error {
		if err := c.read(ctx, call, r, &p); err != nil {
			return err
		}
		return c.run(ctx, call, r, p, stage)
	}
	verify := func(file io.Reader) error {
		var err error
		if res.Facts, err = readGIF(file, p.color); err != nil {
			return err
		}
		return r.compare(res.Facts, p)
	}
	if r.DryRun {
		res.Bytes, err = rehearse(produce, verify)
		return res, err
	}
	if err := checkDestination(); r.Force && err != nil {
		return Result{}, mapOutput(r.Output, err)
	}
	res.Bytes, err = r.output().Publish(produce, verify)
	return res, mapOutput(r.Output, err)
}

func rehearse(produce func(string) error, verify func(io.Reader) error) (int64, error) {
	dir, err := os.MkdirTemp("", "ncly-gifski-")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return platform.FileOutput{Path: filepath.Join(dir, "result.gif")}.Publish(produce, verify)
}

func (c Client) run(ctx context.Context, call provider.Call, r Request, p plan, stage string) error {
	args := append([]string{"--quiet", "--output=" + stage}, p.args...)
	args = append(args, "--")
	for _, path := range r.Inputs {
		if r.Video {
			path = videoArg(path)
		}
		args = append(args, platform.FileArg(path))
	}
	ended, problem := wrap.Exec(ctx, call, c.program(args))
	if problem != nil {
		return &WrapError{*problem}
	}
	return r.mapEnd(ended.Exit, ended.Stderr)
}

// compare checks the GIF against the request, because gifski can exit 0 without the whole result.
func (r Request) compare(f Facts, p plan) error {
	switch {
	case f.Repeat != p.repeat:
		return fmt.Errorf("the GIF repeats %d times", f.Repeat)
	case p.width > 0 && f.Width > p.width, p.height > 0 && f.Height > p.height:
		return fmt.Errorf("the GIF measures %d x %d", f.Width, f.Height)
	case r.Video:
		return nil
	case f.Width > p.source.width, f.Height > p.source.height:
		return fmt.Errorf("the GIF measures %d x %d", f.Width, f.Height)
	}
	shown := len(r.Inputs)
	if r.Flags["bounce"] == "true" {
		shown = 2*shown - 1
	}
	// gifski joins equal frames, so the duration shows whether each image is there.
	want := 100 * float64(shown) / p.fps
	if f.Frames > shown || !f.cut && math.Abs(float64(f.Centiseconds)-want) > 1.5 {
		return fmt.Errorf("the GIF holds %d frames and lasts %d hundredths of a second", f.Frames, f.Centiseconds)
	}
	return nil
}
