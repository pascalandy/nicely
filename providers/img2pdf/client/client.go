// Package client runs img2pdf through sdk/wrap, and reads each PDF back before its publication.
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client holds the manifest that declares img2pdf.
type Client struct{ Manifest []byte }

// Request describes one PDF. Flags holds the flags as the caller wrote them.
type Request struct {
	Output                 string
	Inputs                 []string
	Flags                  map[string]string
	Archive, DryRun, Force bool
	// sources holds the hash of each JPEG and JPEG 2000 input. At least copied of them stay unchanged in the PDF.
	sources map[[32]byte]bool
	copied  int
}

// Result describes the published PDF, or the plan of a dry run.
type Result struct {
	Facts
	Applied  map[string]bool
	Bytes    int64
	Replaces bool
}

// program clears each variable that changes how Python reads or runs img2pdf.
// TZ makes a date mean UTC, as the help of img2pdf promises.
func (c Client) program(args, inputs []string) wrap.Program {
	args = append(append([]string{}, args...), "--")
	for _, path := range inputs {
		args = append(args, platform.FileArg(path))
	}
	return wrap.Program{Name: "img2pdf", Args: args, Manifest: c.Manifest, Env: map[string]string{
		"LC_ALL": "C", "TZ": "UTC", "PYTHONUTF8": "1", "PYTHONPATH": "", "PYTHONHOME": "",
		"PYTHONINSPECT": "", "PYTHONWARNINGS": "", "PYTHONOPTIMIZE": "",
	}}
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

func (r *Request) prepare() (layout, error) {
	if len(r.Inputs) == 0 {
		return layout{}, invalid("input", "no image is given")
	}
	if !strings.EqualFold(filepath.Ext(r.Output), ".pdf") {
		return layout{}, invalid("extension", "the output does not end in .pdf")
	}
	l, err := prepare(r.Flags, len(r.Inputs))
	if err != nil {
		return l, err
	}
	read := append([]string{}, r.Inputs...)
	if r.Archive {
		read = append(read, r.Flags["profile"])
	}
	for _, path := range read {
		if err := platform.CheckRegularInput(path); err != nil {
			return l, invalid("input", "%s", err)
		}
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
	if r.Archive {
		if err := checkProfile(r.Flags["profile"]); err != nil {
			return l, err
		}
		l.args = append(l.args, "--pdfa="+r.Flags["profile"])
	}
	return l, r.readImages(l)
}

// Write makes one PDF. A dry run makes and checks the same PDF in a private temporary folder.
func (c Client) Write(ctx context.Context, call provider.Call, r Request) (Result, error) {
	if _, problem := wrap.Check(ctx, call, c.program(nil, nil)); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	l, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	var res Result
	if _, err := os.Lstat(r.Output); err == nil {
		res.Replaces = true
	}
	produce := func(stage string) error { return c.convert(ctx, call, r, l, stage) }
	verify := func(file io.Reader) error {
		raw, err := io.ReadAll(file)
		if err != nil {
			return err
		}
		if res.Facts, err = r.verify(raw, l); err == nil {
			res.Applied, err = l.applied(res.Facts)
		}
		return err
	}
	if r.DryRun {
		return res, rehearse(produce, verify)
	}
	res.Bytes, err = r.output().Publish(produce, verify)
	return res, mapOutput(r.Output, err)
}

func rehearse(produce func(string) error, verify func(io.Reader) error) error {
	dir, err := os.MkdirTemp("", "ncly-img2pdf-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	stage := filepath.Join(dir, "result.pdf")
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

func (c Client) convert(ctx context.Context, call provider.Call, r Request, l layout, stage string) error {
	try := func(args, inputs []string) error {
		err := c.run(ctx, call, append(args, "--output="+stage), inputs)
		if err != nil || l.flags["colorspace"] != "" {
			return err
		}
		return brokenColors(stage)
	}
	err := try(l.args, r.Inputs)
	var bad *ImageError
	if !errors.As(err, &bad) {
		return err
	}
	bad.Path = r.Inputs[0]
	if len(r.Inputs) == 1 {
		return bad
	}
	// The error names no file, so each image runs alone until one fails the same way.
	for _, path := range r.Inputs {
		var alone *ImageError
		err := try(l.reading, []string{path})
		if errors.As(err, &alone) {
			alone.Path = path
			return alone
		}
		if err != nil {
			return err
		}
	}
	return errors.New("img2pdf refused the images together, and none alone")
}

// brokenColors finds an image that img2pdf stored with a wrong depth. It does so for the transparency
// of a palette with at most 16 colors.
func brokenColors(stage string) error {
	raw, err := os.ReadFile(stage)
	if err != nil {
		return err
	}
	d, err := readPDF(raw, nil)
	switch {
	case err == nil || !d.badColor:
		return nil
	case d.Masked > 0:
		return &ImageError{Cause: "alpha"}
	}
	return &ImageError{Cause: "read"}
}

func (c Client) run(ctx context.Context, call provider.Call, args, inputs []string) error {
	p := c.program(args, inputs)
	p.DiscardStdout = true
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return mapStderr(ended.Stderr)
	}
	return nil
}

// verify compares the PDF with the images and with the request.
func (r Request) verify(raw []byte, l layout) (Facts, error) {
	d, err := readPDF(raw, r.sources)
	if err != nil {
		if d.badColor && l.flags["colorspace"] != "" {
			return d, invalid("colorspace", "an image has other color channels than %s", l.flags["colorspace"])
		}
		if hint := l.sizeFlag(); errors.Is(err, errNoRoom) && hint != "" {
			return d, invalid(hint, "--%s leaves no room for the image", hint)
		}
		return d, err
	}
	if d.Pages < len(r.Inputs) || d.Copied < r.copied {
		return d, fmt.Errorf("the PDF holds %d pages and %d copied images", d.Pages, d.Copied)
	}
	if r.Archive {
		if err := d.checkArchive(raw); err != nil {
			return d, err
		}
	}
	return d, l.comparePages(d.pages)
}
