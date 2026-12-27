// Package client runs kepubify through sdk/wrap, and reads each book whole before and after its conversion.
package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const program = "kepubify"

// Client holds the manifest that declares kepubify.
type Client struct{ Manifest []byte }

// Request describes one converted book.
type Request struct {
	Input, Output, Hyphenation        string
	CSS, Replace                      []string
	Smarten, Reprocess, DryRun, Force bool
}

// Result describes the published book, or the plan of a dry run.
type Result struct {
	Facts
	Bytes    int64
	Replaces bool
}

func (r Request) output() platform.FileOutput {
	return platform.FileOutput{Path: r.Output, Replace: r.Force}
}

// Convert makes one KEPUB file. A dry run makes and checks the same file in a private temporary folder.
func (c Client) Convert(ctx context.Context, call provider.Call, r Request) (Result, error) {
	// The caller allows the replacement of the output as it is now, so its state is taken before any work.
	was, _ := os.Lstat(r.Output)
	o, err := r.prepare()
	if err != nil {
		return Result{}, err
	}
	if _, problem := wrap.Check(ctx, call, wrap.Program{Name: program, Manifest: c.Manifest}); problem != nil {
		return Result{}, &WrapError{*problem}
	}
	res := Result{Replaces: was != nil}
	var sum []byte
	produce := func(stage string) error {
		var err error
		res.Facts, sum, err = c.make(ctx, call, r.Input, o, stage)
		return err
	}
	if r.DryRun {
		dir, err := os.MkdirTemp("", "ncly-kepubify-")
		if err != nil {
			return res, err
		}
		defer func() { _ = os.RemoveAll(dir) }()
		return res, produce(filepath.Join(dir, "result"))
	}
	res.Bytes, err = r.output().Publish(produce, func(file io.Reader) error {
		hash := sha256.New()
		if _, err := io.Copy(hash, file); err != nil {
			return err
		}
		if !slices.Equal(hash.Sum(nil), sum) {
			return errors.New("the checked book changed")
		}
		// This is the last step before the replacement, so another program has the least time to write between them.
		return unchanged(r.Output, was)
	})
	return res, mapOutput(r.Output, err)
}

// unchanged refuses to replace a file that another program wrote during the work, also in place.
// The publication itself refuses a file that was not there before.
func unchanged(path string, was os.FileInfo) error {
	if was == nil {
		return nil
	}
	now, err := os.Lstat(path)
	if err != nil || !platform.Unchanged(was, now) {
		return platform.ErrOutputChanged
	}
	return nil
}

// make converts a private copy of the input, so the tool reads what the client checked, under a name that it accepts.
// It returns the facts of the book at stage, and its SHA-256 sum.
func (c Client) make(ctx context.Context, call provider.Call, input string, o options, stage string) (Facts, []byte, error) {
	folder, name := filepath.Split(stage)
	// kepubify drops each ".." of a path as text, which is wrong after a symlink.
	folder, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return Facts{}, nil, err
	}
	source, plain, final := filepath.Join(folder, "input.epub"), filepath.Join(folder, "plain.kepub.epub"), filepath.Join(folder, "final.kepub.epub")
	if err := copyBook(input, source); err != nil {
		return Facts{}, nil, err
	}
	before, err := openBook(source)
	if err != nil {
		return Facts{}, nil, named(input, err)
	}
	defer before.close()
	if err := before.refuse(); err != nil {
		return Facts{}, nil, named(input, err)
	}
	if err := c.run(ctx, call, input, o.args, source, plain); err != nil {
		return Facts{}, nil, err
	}
	after, err := openBook(plain)
	if err != nil {
		return Facts{}, nil, errDrift
	}
	defer after.close()
	facts, err := compare(before, after, o)
	if err != nil {
		return Facts{}, nil, err
	}
	made := plain
	if len(o.replace) > 0 {
		// The same call without the replacements shows what each one changed.
		if err := c.run(ctx, call, input, slices.Concat(o.args, o.replaceArgs()), source, final); err != nil {
			return Facts{}, nil, err
		}
		changed, err := openBook(final)
		if err != nil {
			return Facts{}, nil, errDrift
		}
		defer changed.close()
		if err := facts.replaced(after, changed, o); err != nil {
			return Facts{}, nil, err
		}
		made = final
	}
	sum, err := fileSum(made)
	if err != nil {
		return Facts{}, nil, err
	}
	// stagedreplace: The temporary book moves to the private stage before FileOutput verifies its digest.
	return facts, sum, os.Rename(made, filepath.Join(folder, name))
}

func fileSum(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	hash := sha256.New()
	_, err = io.Copy(hash, f)
	return hash.Sum(nil), err
}

// lastLine is the line that counts the books of sources/kepubify-source.txt, for one book without an error.
var lastLine = regexp.MustCompile(`\n1 total: ([01]) converted, ([01]) copied, 0 skipped, 0 errored\n$`)

func (c Client) run(ctx context.Context, call provider.Call, input string, options []string, source, output string) error {
	args := append(slices.Clone(options), "--output="+output, "--", source)
	ended, problem := wrap.Exec(ctx, call, wrap.Program{Name: program, Args: args, Manifest: c.Manifest})
	if problem != nil {
		return &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return mapStderr(input, ended.Stderr)
	}
	counts := lastLine.FindSubmatch(ended.Stdout)
	switch {
	case counts == nil:
		return errDrift
	case string(counts[1]) == "1" && string(counts[2]) == "0":
		return nil
	case string(counts[1]) == "0" && string(counts[2]) == "1":
		return &KepubError{input}
	}
	return errDrift
}
