// Package client runs weasyprint through sdk/wrap, and reads each PDF file whole before its publication.
package client

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "weasyprint"
	// logLimit bounds the log. A log that reaches it is cut, so its counts would be too low.
	logLimit = 64 << 20
)

// Client holds the manifest that declares weasyprint.
type Client struct{ Manifest []byte }

// Request describes one PDF file.
type Request struct {
	Input, Output, Variant                   string
	Stylesheets, Attachments                 []string
	Forms, Tags, AllowMissing, DryRun, Force bool
}

// Result describes the published file, or the plan of a dry run.
type Result struct {
	Document
	Losses
	Bytes    int64
	Replaces bool
}

// plan is a checked request: the arguments before the two files, and the MD5 sum of each attachment.
type plan struct {
	args, sums []string
	variant    variant
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

func (r Request) prepare() (plan, error) {
	var p plan
	read := slices.Concat([]string{r.Input}, r.Stylesheets, r.Attachments)
	for _, path := range read {
		if err := platform.CheckRegularInput(path); err != nil {
			return p, invalid("input", "%s", err)
		}
		if err := platform.CheckDistinctPaths(path, r.Output); err != nil {
			return p, invalid("output", "%s", err)
		}
	}
	var known bool
	if p.variant, known = variants[r.Variant]; !known {
		return p, invalid("variant", "unknown variant %q", r.Variant)
	}
	encoding, err := pageEncoding(r.Input)
	if err != nil {
		return p, err
	}
	p.args = append([]string{"--allowed-protocols=file,data"}, encoding...)
	for _, path := range r.Stylesheets {
		file, err := os.Open(path)
		if err != nil {
			return p, invalid("input", "%s", err)
		}
		_ = file.Close()
		p.args = append(p.args, "--stylesheet="+local(path))
	}
	for _, path := range r.Attachments {
		if !p.variant.attaches(path) {
			return p, invalid("attachment", "the variant %s cannot hold this attachment", r.Variant)
		}
		sum, err := fileSum(path)
		if err != nil {
			return p, invalid("input", "%s", err)
		}
		p.args, p.sums = append(p.args, "--attachment="+local(path)), append(p.sums, sum)
	}
	if r.Variant != "" {
		p.args = append(p.args, "--pdf-variant="+r.Variant)
	}
	if r.Forms {
		p.args = append(p.args, "--pdf-forms")
	}
	if r.Tags {
		p.args = append(p.args, "--pdf-tags")
	}
	var exists *OverwriteRequiredError
	if err := mapOutput(r.Output, r.output().Check()); errors.As(err, &exists) {
		return p, err
	} else if err != nil {
		return p, invalid("output", "%s", err)
	}
	return p, nil
}

// local keeps weasyprint from reading a relative path as an option or as a URL.
// weasyprint drops each ".." as text to find the folder of a page, which is wrong after a symlink.
// So local resolves the folder of such a path first.
func local(path string) string {
	if slices.Contains(strings.Split(path, "/"), "..") {
		dir, name := filepath.Split(path)
		if folder, err := filepath.EvalSymlinks(dir); err == nil {
			path = folder + "/" + name
		}
	}
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

func (c Client) program(args ...string) wrap.Program {
	return wrap.Program{Name: program, Args: args, Manifest: c.Manifest, OutputLimit: logLimit, DiscardStdout: true}
}

// Render makes one PDF file. A dry run makes and checks the same file in a private temporary folder.
func (c Client) Render(ctx context.Context, call provider.Call, r Request) (Result, error) {
	// The caller allows the replacement of the output as it is now, so its state is taken before any work.
	was, _ := os.Lstat(r.Output)
	p, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, c.program()); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	res := Result{Replaces: was != nil}
	produce := func(stage string) error {
		var err error
		res.Losses, err = c.draw(ctx, call, r, p, stage)
		return err
	}
	verify := func(file io.Reader) error {
		raw, err := io.ReadAll(file)
		if err != nil {
			return err
		}
		res.Document, err = readDocument(raw)
		if errors.Is(err, errButton) {
			return &PageError{r.Input, "button"}
		}
		if err != nil {
			return err
		}
		res.Missing += res.dropped
		if err := res.accept(r, p.variant); err != nil {
			return err
		}
		if err := res.compare(r, p); err != nil || r.DryRun || !r.Force {
			return err
		}
		// This is the last step before the replacement, so another program has the least time to write between them.
		return unchanged(r.Output, was)
	}
	if r.DryRun {
		return res, rehearse(produce, verify)
	}
	res.Bytes, err = r.output().Publish(produce, verify)
	return res, mapOutput(r.Output, err)
}

// unchanged refuses to replace a file that another program wrote during the work, also in place.
// A file may appear during the version probe before publication starts.
func unchanged(path string, was os.FileInfo) error {
	now, err := os.Lstat(path)
	if was == nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return platform.ErrOutputChanged
	}
	if err != nil || !platform.Unchanged(was, now) {
		return platform.ErrOutputChanged
	}
	return nil
}

func rehearse(produce func(string) error, verify func(io.Reader) error) error {
	dir, err := os.MkdirTemp("", "ncly-weasyprint-")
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

func (c Client) draw(ctx context.Context, call provider.Call, r Request, p plan, stage string) (Losses, error) {
	args := append(slices.Clone(p.args), "--", local(r.Input), local(stage))
	ended, problem := wrap.Exec(ctx, call, c.program(args...))
	switch {
	case problem != nil:
		return Losses{}, &WrapError{*problem}
	case ended.Exit != 0:
		return Losses{}, mapStderr(r.Input, ended.Stderr)
	case len(ended.Stderr) >= logLimit:
		return Losses{}, errors.New("the log of weasyprint is too long")
	}
	losses := countLosses(ended.Stderr)
	// The log names some damaged images and is silent about others. The larger count never counts one twice.
	losses.Missing = max(losses.Missing, len(damagedImages(r.Input, r.Stylesheets)))
	return losses, nil
}

// accept refuses a PDF file that lost a part of its page, unless the caller allows it.
func (l Losses) accept(r Request, v variant) error {
	switch {
	case l.Remote > 0 && !r.AllowMissing:
		return &RemoteError{l.Remote}
	case l.Missing > 0 && !r.AllowMissing:
		return &MissingError{l.Missing}
	case l.Accessibility > 0 && v.tagged:
		return &PageError{r.Input, "accessibility"}
	}
	return nil
}

// compare checks that the PDF file holds what the request asks.
func (d Document) compare(r Request, p plan) error {
	if d.version != p.variant.version || d.declares != p.variant.declares {
		return errors.New("the PDF file declares another variant")
	}
	if (r.Tags || p.variant.tagged) && !d.Tagged {
		return errors.New("the PDF file has no tags")
	}
	for _, sum := range p.sums {
		if !slices.Contains(d.sums, sum) {
			return errors.New("the PDF file lacks an attachment")
		}
	}
	return nil
}
