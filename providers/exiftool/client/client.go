package client

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// outputLimit bounds the text that one read keeps.
const outputLimit = 64_000_000

// Client runs ExifTool through sdk/wrap.
type Client struct {
	Manifest []byte
}

// Target is the file that a command publishes.
type Target struct {
	Output        string
	Force, DryRun bool
}

// Written reports a planned or published file.
type Written struct {
	Output    string
	Bytes     int64
	Overwrite bool
	// Warnings counts what ExifTool reported about the input while it wrote.
	Warnings int
	// Verified is true when the image data of the input and the output have the same hash.
	Verified bool
}

// program never loads a configuration file, because that file is Perl code.
func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "exiftool", Args: append([]string{"-config", ""}, args...), Input: input,
		Env:         map[string]string{"LC_ALL": "C", "EXIFTOOL_HOME": os.DevNull, "PERL5OPT": "", "PERL5LIB": ""},
		OutputLimit: outputLimit, Manifest: c.Manifest,
	}
}

// exec runs one call, and leaves the exit of ExifTool to its caller. It checks the program
// first. A dry run also makes its result here, so it misses no missing program.
func (c Client) exec(ctx context.Context, call provider.Call, input string, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// text runs one call that must succeed, and returns its stdout.
func (c Client) text(ctx context.Context, call provider.Call, input string, args ...string) ([]byte, error) {
	ended, err := c.exec(ctx, call, input, args...)
	if err == nil && ended.Exit != 0 {
		err = mapFailure(input, ended.Stderr)
	}
	return ended.Stdout, err
}

func (c Client) stream(ctx context.Context, call provider.Call, input, stage string, args ...string) error {
	ended, problem, err := wrap.StreamFile(ctx, call, c.program(input, args), stage)
	switch {
	case problem != nil:
		return &WrapOutcomeError{Outcome: *problem}
	case err != nil:
		return runtimeError(input)
	case ended.Exit != 0:
		return mapFailure(input, ended.Stderr)
	}
	return nil
}

func checkInput(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return mapInput(path, err)
	}
	return nil
}

// checkOutput protects each input, and reports whether the run replaces a file.
func checkOutput(t Target, inputs ...string) (platform.FileOutput, bool, error) {
	out := platform.FileOutput{Path: t.Output, Replace: t.Force}
	for _, input := range inputs {
		if err := platform.CheckDistinctPaths(input, t.Output); err != nil {
			return out, false, usage("output", t.Output)
		}
	}
	if err := out.Check(); err != nil {
		return out, false, mapOutput(t.Output, err, usage("output", t.Output))
	}
	_, err := os.Lstat(t.Output)
	return out, err == nil, nil
}

// publish stages one file, then publishes a copy with the same bytes. Each call of ExifTool
// belongs in produce: the guard against a change by another program starts just before it. A dry run makes the
// same file in a private folder and drops it, so it refuses what a run refuses.
func publish(t Target, out platform.FileOutput, input string, produce func(stage string) error) (int64, error) {
	if t.DryRun {
		s, done, err := newScratch()
		if err != nil {
			return 0, err
		}
		defer done()
		return 0, produce(filepath.Join(s.dir, "result"))
	}
	var want [sha256.Size]byte
	size, err := out.Publish(func(stage string) error {
		if err := produce(stage); err != nil {
			return err
		}
		f, err := os.Open(stage)
		if err != nil {
			return runtimeError(input)
		}
		defer func() { _ = f.Close() }()
		want, err = digest(f)
		return err
	}, func(r io.Reader) error {
		got, err := digest(r)
		if err == nil && got != want {
			err = errors.New("the published bytes differ from the staged file")
		}
		return err
	})
	if err != nil {
		return 0, mapOutput(t.Output, err, runtimeError(input))
	}
	return size, nil
}

func digest(r io.Reader) (sum [sha256.Size]byte, err error) {
	h := sha256.New()
	_, err = io.Copy(h, r)
	copy(sum[:], h.Sum(nil))
	return sum, err
}

// scratch is a private folder of links with fixed names. ExifTool expands percent
// codes and wildcards in the paths of some options, so it never gets a path of the user there.
type scratch struct{ dir string }

func newScratch() (scratch, func(), error) {
	dir, err := os.MkdirTemp("", "ncly-exiftool-")
	if err == nil && strings.ContainsAny(dir, "%*?[{~") {
		_ = os.RemoveAll(dir)
		err = errors.New("the temporary folder has a special character")
	}
	if err != nil {
		return scratch{}, nil, runtimeError("TMPDIR")
	}
	return scratch{dir}, func() { _ = os.RemoveAll(dir) }, nil
}

var plainExtension = regexp.MustCompile(`^\.[0-9A-Za-z]{1,8}$`)

func extension(path string) string {
	if ext := filepath.Ext(path); plainExtension.MatchString(ext) {
		return ext
	}
	return ""
}

// link keeps the meaning of a symlink followed by "..", so it never cleans the path.
func (s scratch) link(name, path string) (string, error) {
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", runtimeError(path)
		}
		path = cwd + "/" + path
	}
	link := filepath.Join(s.dir, name)
	if err := os.Symlink(path, link); err != nil {
		return "", runtimeError(path)
	}
	return link, nil
}
