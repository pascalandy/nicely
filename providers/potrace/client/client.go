// Package client runs potrace through sdk/wrap, and compares each result with a first trace of the same images.
package client

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares potrace.
type Client struct{ Manifest []byte }

// Request describes one output file. Only the verb pages takes several images.
type Request struct {
	Options
	Verb, Output  string
	Inputs        []string
	DryRun, Force bool
}

// Result describes the published file, or the plan of a dry run.
type Result struct {
	Bytes                  int64
	Format, Unit, PageSize string
	Pages                  int
	Shapes, Lines, Curves  int
	// ImageWidth and ImageHeight hold the pixels of the first image.
	ImageWidth, ImageHeight int
	// Width and Height hold the size of the first drawing, and 0 for GeoJSON.
	Width, Height float64
	Paths, Groups int
	MeanGray      float64
	Replaces      bool
}

func (c Client) program(args, inputs []string) wrap.Program {
	args = append(append([]string{}, args...), "-o", "-", "--")
	for _, path := range inputs {
		args = append(args, platform.FileArg(path))
	}
	return wrap.Program{Name: "potrace", Args: args, Env: map[string]string{"LC_ALL": "C"}, Manifest: c.Manifest}
}

// run collects the output of potrace. The provider writes each file, because potrace exits 0 on a full disk.
func (c Client) run(ctx context.Context, call provider.Call, args, inputs []string) ([]byte, error) {
	var out bytes.Buffer
	p := c.program(args, inputs)
	p.Stdout = &out
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return nil, &WrapError{*problem}
	}
	if ended.Exit != 0 || len(ended.Stderr) > 0 {
		return nil, mapStderr(inputs[0], ended.Stderr)
	}
	return out.Bytes(), nil
}

// measure traces each image alone into a plain PDF file, which shows its size and its curves.
// A PDF file takes several images, so it also finds the images that another format would drop.
func (c Client) measure(ctx context.Context, call provider.Call, r Request, l layout) ([]page, error) {
	var all []page
	for _, input := range r.Inputs {
		raw, err := c.run(ctx, call, append([]string{"-b", "pdf", "-c"}, l.trace...), []string{input})
		if err != nil {
			return nil, err
		}
		pages, err := parsePDF(raw)
		if err != nil {
			return nil, err
		}
		if len(pages) == 0 {
			return nil, errPDF
		}
		if len(pages) > 1 && (r.Verb != "pages" || l.Format == "xfig") {
			return nil, &MultipleImagesError{input, len(pages)}
		}
		all = append(all, pages...)
	}
	return all, nil
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

func (r Request) prepare() (layout, error) {
	if len(r.Inputs) == 0 {
		return layout{}, invalid("input", "no bitmap is given")
	}
	for _, input := range r.Inputs {
		if err := platform.CheckRegularInput(input); err != nil {
			return layout{}, invalid("input", "%s", err)
		}
	}
	l, err := r.Options.prepare(r.Verb, r.Output)
	if err != nil {
		return l, err
	}
	if l.Format == "xfig" && len(r.Inputs) > 1 {
		return l, invalid("xfig", "an XFig file holds one page")
	}
	for _, input := range r.Inputs {
		if err := platform.CheckDistinctPaths(input, r.Output); err != nil {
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

// Write makes one output file. A dry run makes and checks the same bytes in memory.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	l, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, c.program(nil, nil)); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	source, err := c.measure(ctx, call, r, l)
	if err != nil {
		return Result{}, err
	}
	if err := l.checkPixels(source[0]); err != nil {
		return Result{}, err
	}
	res := Result{
		Format: l.Format, Unit: "pt", PageSize: l.PageSize, Pages: len(source),
		ImageWidth: int(source[0].width), ImageHeight: int(source[0].height),
	}
	if l.pixels {
		res.Unit = "px"
	}
	for _, p := range source {
		res.Shapes, res.Lines, res.Curves = res.Shapes+p.shapes, res.Lines+p.lines, res.Curves+p.curves
	}
	if _, err := os.Lstat(r.Output); err == nil {
		res.Replaces = true
	}
	draw := func() ([]byte, error) {
		raw, err := c.run(ctx, call, append(l.output, l.trace...), r.Inputs)
		if err != nil {
			return nil, err
		}
		first, m, err := l.verify(raw, source)
		res.Width, res.Height, res.Paths, res.Groups, res.MeanGray = first.width, first.height, m.paths, m.groups, m.gray
		return raw, err
	}
	if r.DryRun {
		_, err := draw()
		return res, err
	}
	// The drawing runs inside Publish, which then sees every change of the output since its start.
	var raw []byte
	res.Bytes, err = r.output().Publish(func(stage string) error {
		var err error
		if raw, err = draw(); err != nil {
			return err
		}
		return os.WriteFile(stage, raw, 0o600)
	}, func(saved io.Reader) error {
		got, err := io.ReadAll(saved)
		if err == nil && !bytes.Equal(got, raw) {
			err = errors.New("the saved file differs from the drawing")
		}
		return err
	})
	return res, mapOutput(r.Output, err)
}

// verify decodes the drawing whole, then compares it with the first trace. It returns the first page.
func (l layout) verify(raw []byte, source []page) (page, marks, error) {
	var m marks
	var err error
	pages := make([]page, 1)
	switch l.backend {
	case "pdf", "pdfpage":
		pages, err = parsePDF(raw)
	case "eps", "ps":
		pages, err = parsePostScript(raw, l.backend == "eps", l.Compression)
	case "svg", "gimppath":
		pages[0], m, err = l.parseSVG(raw)
	case "dxf":
		pages[0], err = parseDXF(raw)
	case "geojson":
		pages[0], err = parseGeoJSON(raw)
	case "xfig":
		pages[0], err = parseXFig(raw, l.PageSize)
		pages[0].width, pages[0].height = l.page[0], l.page[1]
	case "pgm":
		pages[0], m, err = parsePGM(raw)
	}
	if err != nil {
		return page{}, m, err
	}
	if len(pages) != len(source) {
		return page{}, m, errors.New("the drawing has another number of pages")
	}
	for i, p := range pages {
		if l.backend != "pgm" && p.shapes != source[i].shapes {
			return p, m, errors.New("the drawing has another number of shapes")
		}
		if l.backend != "geojson" {
			if err := l.compareSize(source[i], p); err != nil {
				return p, m, err
			}
		}
	}
	return pages[0], m, nil
}
