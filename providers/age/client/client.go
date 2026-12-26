// Package client runs age through sdk/wrap on private paths, and checks each result before its publication.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	batchpass = "age-plugin-batchpass"
	// passphraseLimit bounds a passphrase file.
	passphraseLimit = 4096
)

// Client holds the manifest that declares the programs.
type Client struct{ Manifest []byte }

// Target is the pair of files that each command has.
type Target struct {
	Input, Output string
	Force, DryRun bool
}

// Passphrase names the file that holds the passphrase. Factor is the scrypt work factor to use or to accept.
type Passphrase struct {
	File   string
	Factor int
}

// job is one checked call of age.
type job struct {
	Target
	args []string
	env  map[string]string
	keys []string
	out  platform.FileOutput
	size int64
	// opens marks a decryption, whose content can be empty.
	opens bool
}

// environment removes what would change a result behind the caller's back. An empty value removes a variable.
// AGE_PQC_REQUIRED stays, because it is a safety rule that the user chose.
func environment() map[string]string {
	return map[string]string{
		"AGE_PASSPHRASE": "", "AGE_PASSPHRASE_FD": "", "AGE_PASSPHRASE_WORK_FACTOR": "", "AGE_PASSPHRASE_MAX_WORK_FACTOR": "",
		"AGE_PQC_WARNINGS": "", "AGEDEBUG": "",
	}
}

func (c Client) check(ctx context.Context, call provider.Call, names ...string) error {
	for _, name := range names {
		if _, problem := wrap.Check(ctx, call, wrap.Program{Name: name, Manifest: c.Manifest}); problem != nil {
			return &WrapError{*problem}
		}
	}
	return nil
}

func (c Client) program(j job, input string) wrap.Program {
	return wrap.Program{
		Name: "age", Args: append(j.args, "--", platform.FileArg(input)), Env: j.env, Manifest: c.Manifest, Input: j.Input,
	}
}

func (j job) ended(e wrap.Ended) error {
	if e.Exit != 0 {
		return mapStderr(j.Input, j.keys, e.Stderr)
	}
	return nil
}

// stream runs age on an input and sends its output to w.
func (c Client) stream(ctx context.Context, call provider.Call, j job, input string, w io.Writer) (wrap.Ended, error) {
	p := c.program(j, input)
	p.Stdout = w
	e, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return e, &WrapError{*problem}
	}
	return e, j.ended(e)
}

func checkInput(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, "file_not_found", path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	return invalid("input", "%s", err)
}

// prepare checks each path before any work.
func (j *job) prepare() error {
	for _, path := range append([]string{j.Input}, j.keys...) {
		if err := checkInput(path); err != nil {
			return err
		}
		if err := platform.CheckDistinctPaths(path, j.Output); err != nil {
			return invalid("same_file", "the output is also an input of this call")
		}
	}
	info, err := os.Stat(j.Input)
	if err != nil {
		return err
	}
	j.size = info.Size()
	j.out = platform.FileOutput{Path: j.Output, Replace: j.Force}
	return outputError(j.Output, j.out.Check())
}

func (j job) overwrites() bool {
	_, err := os.Lstat(j.Output)
	return err == nil
}

func outputError(path string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, platform.ErrOutputChanged):
		return fail(CodeOutputConflict, "output_conflict", path)
	case errors.Is(err, fs.ErrExist):
		return &OverwriteError{path}
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrInvalid):
		return invalid("output", "%s", err)
	}
	return err
}

// publish runs age into a private file, and gives that file its name only after a full success.
func (c Client) publish(ctx context.Context, call provider.Call, j job, verify func(io.Reader) error) (int64, wrap.Ended, error) {
	var e wrap.Ended
	var failed error
	written, err := j.out.Publish(func(stage string) error {
		var problem error
		e, problem = c.produce(ctx, call, j, stage)
		failed = problem
		return problem
	}, func(r io.Reader) error {
		failed = verify(r)
		return failed
	})
	if failed != nil {
		return 0, e, failed
	}
	return written, e, outputError(j.Output, err)
}

func (c Client) produce(ctx context.Context, call provider.Call, j job, stage string) (wrap.Ended, error) {
	e, problem, err := wrap.StreamFile(ctx, call, c.program(j, j.Input), stage)
	if problem != nil {
		return e, &WrapError{*problem}
	}
	if err != nil {
		return e, err
	}
	if err := j.ended(e); err != nil {
		return e, err
	}
	info, err := os.Stat(stage)
	if err == nil && info.Size() == 0 {
		return e, j.nothing()
	}
	return e, err
}

// nothing explains a run that wrote no byte. Only a file that shows an empty content explains it, so anything else is a failure of age.
func (j job) nothing() error {
	if j.opens {
		if sealed, err := readFile(j.Input); err == nil && sealed.Content == 0 {
			return fail(CodeEmptyOutput, "empty_output", j.Input)
		}
	}
	return fail(contract.Runtime, "runtime", j.Input)
}

// environ reads the passphrase, and gives the variables that carry it to the plugin.
func (p Passphrase) environ(factor string) (map[string]string, error) {
	if err := checkInput(p.File); err != nil {
		return nil, err
	}
	f, err := os.Open(p.File)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, passphraseLimit+1))
	if err != nil {
		return nil, err
	}
	text := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if text == "" || len(data) > passphraseLimit || !utf8.ValidString(text) || strings.ContainsAny(text, "\n\r\x00") {
		return nil, fail(CodeInvalidPassphrase, "invalid_passphrase_file", p.File)
	}
	env := environment()
	env["AGE_PASSPHRASE"], env[factor] = text, strconv.Itoa(p.Factor)
	return env, nil
}
