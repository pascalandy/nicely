package client

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Request describes one output file. Verb is the last word of the command.
type Request struct {
	Verb, Input, Output, Format, Speed string
	// Index is the place of a cover, from 1. Program is the number of a program.
	Index, Program int
	DryRun, Force  bool
}

// Result describes the published file, or the plan of a dry run.
type Result struct {
	Media
	Bytes    int64
	Replaces bool
	// Covers counts the cover images of the file.
	Covers    int
	CoverType string
	// Nodes counts the objects of a graph.
	Nodes int
	// was is the file to replace, as it was before the work.
	was fs.FileInfo
	// Packets counts the packets of the program. Skipped counts those before its first table.
	Packets, Skipped int64
}

// job makes one output. Produce writes it at a private path, and verify reads it whole.
// A dry run calls only plan, which gives the same refusals.
type job struct {
	plan    func() error
	produce func(stage string) error
	verify  func(io.Reader) error
}

// Write makes the file in a private folder, checks it, then publishes it.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	options, err := r.check()
	if err != nil {
		return Result{}, err
	}
	// The caller allows the replacement of the output as it is now, so its state is taken before any call.
	was, err := os.Lstat(r.Output)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Result{}, invalid("output", "%s", err)
	}
	// A missing program leads the question about an occupied output.
	if err := c.check(ctx, call); err != nil {
		return Result{}, err
	}
	out := platform.FileOutput{Path: r.Output, Replace: r.Force}
	if err := out.Check(); errors.Is(err, fs.ErrExist) {
		return Result{}, &OverwriteRequiredError{r.Output}
	} else if err != nil {
		return Result{}, invalid("output", "%s", err)
	}
	res := Result{Replaces: was != nil, was: was}
	if err := checkReferences(r.Input); err != nil {
		return Result{}, err
	}
	if res.Media, err = c.inspect(ctx, call, r.Input); err != nil {
		return Result{}, err
	}
	j, err := c.job(ctx, call, r, options, &res)
	if err != nil {
		return Result{}, err
	}
	if r.DryRun {
		err = j.plan()
	} else {
		res.Bytes, err = out.Publish(j.produce, func(file io.Reader) error {
			// This is the last step before the replacement, so another program has the least time to write between them.
			return errors.Join(j.verify(file), res.changed(r))
		})
	}
	if errors.Is(err, errEmpty) {
		err = &NoContentError{r.Input, r.Verb}
	}
	return res, mapOutput(r.Output, err)
}

// check refuses each wrong option and path that the call alone shows. It gives the options of a report.
func (r Request) check() ([]string, error) {
	options, err := speedOption(r.Speed)
	if err != nil {
		return nil, err
	}
	_, known := map[string]map[string]format{"report": reportFormats, "graph": graphFormats, "trace": traceFormats}[r.Verb][r.Format]
	switch {
	case !known && r.Verb != "cover" && r.Verb != "program":
		return nil, invalid("format", "unknown --format value")
	case r.Verb == "cover" && r.Index < 1:
		return nil, invalid("index", "invalid --index value")
	case r.Verb == "program" && (r.Program < 1 || r.Program > 65535):
		return nil, invalid("program", "invalid --program value")
	// mediainfo splits the path of an extracted program at these characters.
	case r.Verb == "program" && strings.ContainsAny(r.Output, ";\""):
		return nil, invalid("program-output", "the output path holds a semicolon or a quote")
	}
	if err := checkInput(r.Input); err != nil {
		return nil, err
	}
	if err := platform.CheckDistinctPaths(r.Input, r.Output); err != nil {
		return nil, invalid("output", "%s", err)
	}
	return options, nil
}

// changed tells whether another program wrote the output since the start of the work.
// Without --force, the publication itself refuses an output that exists.
func (res Result) changed(r Request) error {
	now, err := os.Lstat(r.Output)
	was := res.was
	if !r.Force || was == nil && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || was == nil || !os.SameFile(was, now) || was.Mode() != now.Mode() || was.Size() != now.Size() || !was.ModTime().Equal(now.ModTime()) {
		return errChanged
	}
	return nil
}

// graphNode finds the first line of each object in the text form of a graph.
var graphNode = regexp.MustCompile(`(?m)^\s+\w+ \[$`)

func (c Client) job(ctx context.Context, call provider.Call, r Request, options []string, res *Result) (job, error) {
	switch r.Verb {
	case "report":
		return c.document(ctx, call, r, reportFormats[r.Format], options)
	case "trace":
		return c.document(ctx, call, r, traceFormats[r.Format], []string{"--Details=1"})
	case "graph":
		// The picture draws the message about missing content as shapes, so the text form tells it.
		dot, _, err := c.capture(ctx, call, r.Input, graphFormats["dot"].options()...)
		if err != nil {
			return job{}, err
		}
		res.Nodes = len(graphNode.FindAll(dot, -1))
		if res.Nodes == 0 {
			if bytes.Contains(dot, []byte("message [shape=plaintext")) {
				return job{}, &NoContentError{r.Input, r.Verb}
			}
			return job{}, errShape
		}
		return c.document(ctx, call, r, graphFormats[r.Format], nil)
	case "cover":
		return c.cover(ctx, call, r, res)
	case "program":
		return c.extractProgram(ctx, call, r, res)
	}
	return job{}, errors.New("unknown output")
}

// document gives the job of an output that mediainfo writes on stdout.
func (c Client) document(ctx context.Context, call provider.Call, r Request, f format, options []string) (job, error) {
	options = append(options, f.options()...)
	return job{
		plan: func() error { return c.readThrough(ctx, call, r.Input, f.verify, options) },
		produce: func(stage string) error {
			return c.stream(ctx, call, r.Input, stage, options...)
		},
		verify: f.verify,
	}, nil
}

// readThrough checks an output while mediainfo writes it, so a dry run saves nothing.
func (c Client) readThrough(ctx context.Context, call provider.Call, input string, verify func(io.Reader) error, options []string) error {
	r, w := io.Pipe()
	checked := make(chan error, 1)
	go func() {
		err := verify(r)
		_, _ = io.Copy(io.Discard, r)
		checked <- err
	}()
	p := c.program(input, fileArgs(input, options)...)
	p.Stdout = w
	ended, problem := wrap.Exec(ctx, call, p)
	_ = w.Close()
	err := <-checked
	if problem != nil {
		return &WrapError{*problem}
	}
	return errors.Join(mapExit(ended), err)
}

// imageStarts holds the first bytes of the image types that a media file embeds.
var imageStarts = []struct{ start, name string }{
	{"\x89PNG\r\n\x1a\n", "image/png"},
	{"\xff\xd8\xff", "image/jpeg"},
	{"GIF8", "image/gif"},
	{"RIFF", "image/webp"},
	{"BM", "image/bmp"},
	{"II*\x00", "image/tiff"},
	{"MM\x00*", "image/tiff"},
}

// whole tells whether an image from a cut file reaches its own end. It calls a type without a known end cut.
func whole(image []byte, kind string) bool {
	switch kind {
	case "image/png":
		return bytes.HasSuffix(image, []byte("IEND\xaeB`\x82"))
	case "image/jpeg":
		return bytes.HasSuffix(image, []byte("\xff\xd9"))
	case "image/gif":
		return bytes.HasSuffix(image, []byte("\x00;"))
	case "image/webp":
		const header = 8
		return len(image) >= header && int64(len(image)) >= header+int64(binary.LittleEndian.Uint32(image[4:header]))
	}
	return false
}

func (c Client) cover(ctx context.Context, call provider.Call, r Request, res *Result) (job, error) {
	data, _, err := c.capture(ctx, call, r.Input, "--Cover_Data=base64", "--Output=General;%Cover_Data%")
	if err != nil {
		return job{}, err
	}
	text := strings.TrimSpace(string(data))
	if text == "" {
		return job{}, &NoContentError{r.Input, r.Verb}
	}
	covers := strings.Split(text, " / ")
	res.Covers = len(covers)
	if r.Index > len(covers) {
		return job{}, invalid("index", "the file has %d cover images", len(covers))
	}
	image, err := base64.StdEncoding.DecodeString(covers[r.Index-1])
	if err != nil {
		return job{}, errors.Join(errShape, err)
	}
	for _, row := range imageStarts {
		if bytes.HasPrefix(image, []byte(row.start)) {
			res.CoverType = row.name
			break
		}
	}
	if res.CoverType == "" {
		return job{}, errShape
	}
	if res.Truncated && !whole(image, res.CoverType) {
		return job{}, &NoContentError{r.Input, "cut-cover"}
	}
	return job{
		plan:    func() error { return nil },
		produce: func(stage string) error { return os.WriteFile(stage, image, 0o600) },
		verify: func(file io.Reader) error {
			if saved, err := io.ReadAll(file); err != nil || !bytes.Equal(saved, image) {
				return errors.Join(errShape, err)
			}
			return nil
		},
	}, nil
}
