package client

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strconv"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// The compression levels that the manual allows, and its default.
const (
	MinLevel     = 1
	MaxLevel     = 19
	DefaultLevel = 4
)

// Client runs ncdu through sdk/wrap.
type Client struct {
	Manifest []byte
}

// Output says where and how to write an export.
type Output struct {
	Path string
	// Replace allows an existing file to be replaced.
	Replace bool
	// Extended keeps owners, modes, and dates.
	Extended bool
	// Level is the Zstandard level. Zero writes plain JSON.
	Level int
	// DryRun stops before the first write.
	DryRun bool
}

// Scan selects what an export holds.
type Scan struct {
	Folder string
	// Patterns and PatternFile name the files to leave out.
	Patterns    []string
	PatternFile string
}

// Result is a saved or planned export.
type Result struct {
	Totals
	Overwrite    bool
	BytesWritten int64
	// DetailsDropped says that the source has owners, modes, and dates that the output lacks.
	DetailsDropped bool
}

func (o Output) flags() []string {
	var flags []string
	if o.Extended {
		flags = append(flags, "--extended")
	}
	if o.Level > 0 {
		flags = append(flags, "--compress", "--compress-level="+strconv.Itoa(o.Level))
	}
	return flags
}

// program writes every export on stdout. It ignores the config files of the
// user, because their options can change an export.
func (c Client) program(args []string) wrap.Program {
	return wrap.Program{Name: "ncdu", Args: append([]string{"--ignore-config", "-0", "-o", "-"}, args...), Manifest: c.Manifest}
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil)); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	return nil
}

// exitAborted is how the runner reports SIGABRT. ncdu 2.9.2 aborts on an export that ends inside a number.
const exitAborted = 134

// capture runs ncdu into a file without a name, so a scan never lists its own
// output. The caller closes the file. Input names what a failure refuses.
func (c Client) capture(ctx context.Context, call provider.Call, input string, args ...string) (*os.File, error) {
	f, err := os.CreateTemp("", "ncly-ncdu-")
	if err != nil {
		return nil, runtimeError()
	}
	if err := os.Remove(f.Name()); err != nil {
		_ = f.Close()
		return nil, runtimeError()
	}
	p := c.program(args)
	p.Stdout = f
	ended, problem := wrap.Exec(ctx, call, p)
	switch {
	case problem != nil:
		err = &WrapOutcomeError{Outcome: *problem}
	case ended.Exit == exitAborted && slices.Contains(args, "-f"):
		err = &Error{Code: CodeInvalidExport, Reason: "invalid_export", Value: input}
	case ended.Exit != 0:
		err = mapStderr(ended.Stderr, input)
	default:
		if _, seekErr := f.Seek(0, io.SeekStart); seekErr != nil {
			err = runtimeError()
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// read lets ncdu check a whole export, plain or compressed, and sums it up.
func (c Client) read(ctx context.Context, call provider.Call, path string) (Totals, error) {
	f, err := c.capture(ctx, call, path, "--extended", "-f", platform.FileArg(path))
	if err != nil {
		return Totals{}, err
	}
	defer func() { _ = f.Close() }()
	totals, err := readTotals(f)
	if err != nil {
		return Totals{}, runtimeError()
	}
	return totals, nil
}

// destination is a checked output. found is the file that stood there at the check, or nil.
type destination struct {
	platform.FileOutput
	found os.FileInfo
}

// unchanged tells whether the output is still what the check found. A scan can take
// minutes before Publish starts to watch the output.
func (d destination) unchanged() bool {
	now, err := os.Lstat(d.Path)
	if err != nil || d.found == nil {
		return errors.Is(err, fs.ErrNotExist) && d.found == nil
	}
	return platform.Unchanged(d.found, now)
}

// checkOutput refuses an output that is an input or is occupied.
func (o Output) checkOutput(inputs ...string) (destination, error) {
	for _, input := range inputs {
		if platform.CheckDistinctPaths(input, o.Path) != nil {
			return destination{}, Usage("same_path", o.Path)
		}
	}
	out := destination{FileOutput: platform.FileOutput{Path: o.Path, Replace: o.Replace}}
	if err := out.Check(); err != nil {
		return out, outputError(err, o.Path)
	}
	found, err := os.Lstat(o.Path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out, outputError(err, o.Path)
	}
	out.found = found
	return out, nil
}

// publish saves a captured export after it read the staged copy back. With
// want, the copy must have these totals.
func (c Client) publish(ctx context.Context, call provider.Call, out destination, captured io.Reader, want *Totals) (Totals, int64, error) {
	var totals Totals
	var staged []byte
	size, err := out.Publish(func(stage string) error {
		if !out.unchanged() {
			return platform.ErrOutputChanged
		}
		f, err := os.OpenFile(stage, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, err = io.Copy(io.MultiWriter(f, hash), captured)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return runtimeError()
		}
		staged = hash.Sum(nil)
		if totals, err = c.read(ctx, call, stage); err != nil {
			return ownFault(err)
		}
		if want != nil && totals != *want {
			return runtimeError()
		}
		return nil
	}, func(r io.Reader) error {
		hash := sha256.New()
		if _, err := io.Copy(hash, r); err != nil || !bytes.Equal(hash.Sum(nil), staged) {
			return runtimeError()
		}
		return nil
	})
	return totals, size, outputError(err, out.Path)
}

// Export scans a folder into a new export.
func (c Client) Export(ctx context.Context, call provider.Call, scan Scan, to Output) (Result, error) {
	checkDestination := platform.WatchOutput(to.Path)
	if err := c.check(ctx, call); err != nil {
		return Result{}, err
	}
	if err := scan.checkInputs(); err != nil {
		return Result{}, err
	}
	if err := checkDestination(); to.Replace && err != nil {
		return Result{}, outputError(err, to.Path)
	}
	out, err := to.checkOutput(scan.PatternFile)
	overwrite := out.found != nil
	if err != nil || to.DryRun {
		return Result{Overwrite: overwrite}, err
	}
	args := append(to.flags(), "--one-file-system")
	for _, pattern := range scan.Patterns {
		args = append(args, "--exclude="+pattern)
	}
	if scan.PatternFile != "" {
		args = append(args, "--exclude-from="+platform.FileArg(scan.PatternFile))
	}
	captured, err := c.capture(ctx, call, scan.Folder, append(args, "--", scan.Folder)...)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = captured.Close() }()
	totals, size, err := c.publish(ctx, call, out, captured, nil)
	return Result{Totals: totals, Overwrite: overwrite, BytesWritten: size}, err
}

// Convert reads an export and writes it again. A dry run reads it too.
func (c Client) Convert(ctx context.Context, call provider.Call, source string, to Output) (Result, error) {
	checkDestination := platform.WatchOutput(to.Path)
	if err := c.check(ctx, call); err != nil {
		return Result{}, err
	}
	if err := checkSource(source); err != nil {
		return Result{}, err
	}
	if err := checkDestination(); to.Replace && err != nil {
		return Result{}, outputError(err, to.Path)
	}
	out, err := to.checkOutput(source)
	if err != nil {
		return Result{}, err
	}
	before, err := c.read(ctx, call, source)
	if err != nil {
		return Result{}, err
	}
	result := Result{Totals: before, Overwrite: out.found != nil, DetailsDropped: before.Extended && !to.Extended}
	result.Extended = before.Extended && to.Extended
	if to.DryRun {
		return result, nil
	}
	captured, err := c.capture(ctx, call, source, append(to.flags(), "-f", platform.FileArg(source))...)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = captured.Close() }()
	_, result.BytesWritten, err = c.publish(ctx, call, out, captured, &result.Totals)
	return result, err
}
