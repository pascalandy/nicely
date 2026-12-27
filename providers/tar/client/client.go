package client

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// stagePrefix starts the name of each private folder, as platform.FileOutput names its own.
const stagePrefix = ".ncly-"

// listingLimit bounds the text of a listing or a comparison.
const listingLimit = 100_000_000

// Client runs GNU tar.
type Client struct{ Manifest []byte }

// environment removes each variable that adds options to tar, and fixes the language of its messages.
func environment() map[string]string {
	return map[string]string{
		"LC_ALL": "C", "TAR_OPTIONS": "", "TAPE": "", "POSIXLY_CORRECT": "",
		"VERSION_CONTROL": "", "SIMPLE_BACKUP_SUFFIX": "",
	}
}

func (c Client) program(input string, args []string, stdout io.Writer) wrap.Program {
	return wrap.Program{
		Name: "tar", Args: args, Env: environment(), Stdout: stdout,
		OutputLimit: listingLimit, Manifest: c.Manifest, Input: input,
	}
}

func (c Client) readyToWrite(ctx context.Context, call provider.Call, t Target) error {
	check := platform.WatchOutput(t.Output)
	if err := c.ready(ctx, call); err != nil {
		return err
	}
	if t.Force {
		return publishError(ctx, check(), t.Output)
	}
	return nil
}

// ready checks that the tar of PATH is GNU tar. bsdtar lacks --delete and other options.
func (c Client) ready(ctx context.Context, call provider.Call) error {
	found, problem := wrap.Check(ctx, call, c.program("", nil, nil))
	if problem != nil {
		return &WrapOutcomeError{*problem}
	}
	var stdout, stderr runner.Capture
	stdout.Limit, stderr.Limit = 4096, 4096
	result, err := runner.Run(ctx, runner.Program{
		Path: found.Path, Args: []string{"--version"}, Env: runner.Environ(os.Environ(), environment()),
		Stdout: &stdout, Stderr: &stderr, Limit: wrap.ProbeLimit, KeepParentReaper: true,
	})
	switch {
	case err != nil:
		return &RuntimeError{err}
	case result.Signal != nil:
		return &WrapOutcomeError{contract.Outcome{Signal: contract.StopSignal(result.Signal)}}
	case strings.Contains(string(stdout.Bytes()), "GNU tar"):
		return nil
	}
	return &WrapOutcomeError{provider.Fail(call, contract.PrereqMissing, "tar.error.not_gnu", "tar.hint.not_gnu", nil)}
}

func (c Client) exec(ctx context.Context, call provider.Call, input string, args []string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args, nil))
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{*problem}
	}
	return ended, nil
}

// archiveFlag names an archive. --force-local keeps a colon from selecting a remote host.
func archiveFlag(path string) []string {
	return []string{"--force-local", "--file=" + platform.FileArg(path)}
}

// checkArchive refuses a path that is not a plain tar archive. tar starts gzip or another program
// by itself on a compressed archive, so its first header must be valid before tar reads it.
func checkArchive(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return fileError(err, path, BadInput)
	}
	f, err := os.Open(path)
	if err != nil {
		return fileError(err, path, "")
	}
	defer func() { _ = f.Close() }()
	block := make([]byte, blockSize)
	n, _ := io.ReadFull(f, block)
	if isCompressed(block[:n]) && !validHeader(block) {
		return refuse(CompressedArchive, path)
	}
	info, err := f.Stat()
	if err != nil {
		return fileError(err, path, "")
	}
	// tar reads an archive that was cut inside its last zeros, but --append then damages it.
	if n < blockSize || !validHeader(block) || info.Size()%blockSize != 0 {
		return refuse(InvalidArchive, path)
	}
	return nil
}

// checkEnd requires the two zero blocks that end an archive, and nothing but zeros after them.
// tar lists an archive that was cut between two members, or that hides a second archive, without a word.
func checkEnd(path string, end int64) error {
	f, err := os.Open(path)
	if err != nil {
		return fileError(err, path, "")
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(end, io.SeekStart); err != nil {
		return fileError(err, path, InvalidArchive)
	}
	zeros, clean, err := onlyZeros(f)
	switch {
	case err != nil:
		return fileError(err, path, InvalidArchive)
	case !clean:
		return refuse(TrailingData, path)
	case zeros < endSize:
		return refuse(InvalidArchive, path)
	}
	return nil
}
