// Package client runs rsvg-convert through sdk/wrap, and decodes each output file whole before its publication.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "rsvg-convert"

// Client holds the manifest that declares rsvg-convert.
type Client struct{ Manifest []byte }

// Request describes one output file. Only the verb pages takes several inputs.
type Request struct {
	Options
	Verb, Output  string
	Inputs        []string
	DryRun, Force bool
}

// Result describes the published file, or the plan of a dry run.
type Result struct {
	drawing
	losses
	Format   string
	Bytes    int64
	Replaces bool
}

// drawing is what the decoder of a format reads. Width and Height describe the first page in Unit.
type drawing struct {
	Width, Height float64
	Unit          string
	Pages         int
	sizes         [][2]float64
	// Transparent and Visible describe a PNG image, and Elements an SVG file.
	Transparent       bool
	Visible, Elements int
}

func (c Client) program(args, inputs []string) wrap.Program {
	args = append(append([]string{}, args...), "--")
	for _, path := range inputs {
		args = append(args, local(path))
	}
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, Env: map[string]string{
		"LC_ALL": "C", "LANGUAGE": "", "RSVG_LOG": "1", "SOURCE_DATE_EPOCH": strconv.FormatInt(time.Now().Unix(), 10),
	}}
}

// local keeps rsvg-convert from reading a relative path as an option or as a URL.
func local(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

func (r Request) prepare() (layout, error) {
	if len(r.Inputs) == 0 {
		return layout{}, invalid("input", "no SVG file is given")
	}
	read := r.Inputs
	if r.Stylesheet != "" {
		read = append(append([]string{}, read...), r.Stylesheet)
	}
	for _, path := range read {
		if err := platform.CheckRegularInput(path); err != nil {
			return layout{}, invalid("input", "%s", err)
		}
	}
	l, err := r.Options.prepare(r.Verb, r.Output)
	if err != nil {
		return l, err
	}
	if len(r.Inputs) > 1 && l.format != "pdf" && l.format != "ps" {
		return l, invalid("several", "the format %s takes one SVG file", l.format)
	}
	for _, path := range read {
		if err := platform.CheckDistinctPaths(path, r.Output); err != nil {
			return l, invalid("output", "%s", err)
		}
	}
	var exists *OverwriteRequiredError
	if err := mapOutput(r.Output, r.output().Check()); errors.As(err, &exists) {
		return l, err
	} else if err != nil {
		return l, invalid("output", "%s", err)
	}
	return l, nil
}

// Write makes one output file. A dry run makes and checks the same file in a private temporary folder.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	l, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, c.program(nil, nil)); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	res := Result{Format: l.format}
	if _, err := os.Lstat(r.Output); err == nil {
		res.Replaces = true
	}
	produce := func(stage string) error {
		lost, err := c.draw(ctx, call, r, l, stage)
		res.losses = lost
		return err
	}
	verify := func(file io.Reader) error {
		var err error
		res.drawing, err = l.verify(file, len(r.Inputs))
		return err
	}
	if r.DryRun {
		return res, rehearse(produce, verify)
	}
	res.Bytes, err = r.output().Publish(produce, verify)
	return res, mapOutput(r.Output, err)
}

func rehearse(produce func(string) error, verify func(io.Reader) error) error {
	dir, err := os.MkdirTemp("", "ncly-librsvg-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "result")
	if err := produce(stage); err != nil {
		return err
	}
	file, err := os.Open(stage)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	return verify(file)
}

// draw writes the stage file. The log on stdout names each resource that rsvg-convert drops with exit 0.
func (c Client) draw(ctx context.Context, call provider.Call, r Request, l layout, stage string) (losses, error) {
	var log logReader
	p := c.program(append(l.args, "--output="+local(stage)), r.Inputs)
	p.Stdout = &log
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return losses{}, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return losses{}, mapStderr(r.Inputs, ended.Stderr)
	}
	if bytes.Contains(ended.Stderr, []byte(fontLoss)) {
		return losses{}, invalid("scale", "the text cannot be drawn at this size")
	}
	if log.Missing > 0 && !r.AllowMissing {
		return log.losses, &MissingError{log.Missing}
	}
	return log.losses, nil
}

// verify decodes the file whole, then compares its pages with the request.
func (l layout) verify(file io.Reader, inputs int) (drawing, error) {
	var d drawing
	var err error
	if l.format == "png" {
		d, err = readPNG(file)
	} else {
		var raw []byte
		if raw, err = io.ReadAll(file); err != nil {
			return d, err
		}
		switch l.format {
		case "svg":
			d, err = parseSVG(raw)
		case "ps", "eps":
			d, err = parsePostScript(raw, l.format == "eps")
		default:
			d, err = parsePDF(raw, l.format)
		}
	}
	if err != nil {
		return d, err
	}
	if len(d.sizes) != inputs {
		return d, errors.New("the file has another number of pages")
	}
	d.Pages, d.Width, d.Height = inputs, d.sizes[0][0], d.sizes[0][1]
	for _, size := range d.sizes {
		if err := l.compareSize(size, d.Unit); err != nil {
			return d, err
		}
	}
	return d, nil
}
