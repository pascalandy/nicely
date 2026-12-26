package client

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// outputLimit bounds the report of rsync about a large folder.
const outputLimit = 256_000_000

// Client runs local rsync jobs. It never builds an argument that names another machine.
type Client struct{ Manifest []byte }

// environment removes each default that rsync reads from the caller.
// The fixed home hides ~/.popt, which can redefine any option.
func environment() map[string]string {
	env := map[string]string{"LC_ALL": "C", "TZ": "UTC0", "HOME": os.DevNull}
	for _, name := range []string{
		"CVSIGNORE", "RSYNC_CHECKSUM_LIST", "RSYNC_COMPRESS_LIST", "RSYNC_CONNECT_PROG", "RSYNC_ICONV",
		"RSYNC_MAX_ALLOC", "RSYNC_OLD_ARGS", "RSYNC_PARTIAL_DIR", "RSYNC_PASSWORD", "RSYNC_PROTECT_ARGS",
		"RSYNC_PROXY", "RSYNC_RSH", "RSYNC_SHELL",
	} {
		env[name] = ""
	}
	return env
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "rsync", Args: args, Env: environment(), Manifest: c.Manifest,
		Input: input, OutputLimit: outputLimit,
	}
}

func (c Client) check(ctx context.Context, call provider.Call) error {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return &OutcomeError{Outcome: *problem}
	}
	return nil
}

func (c Client) exec(ctx context.Context, call provider.Call, input string, args ...string) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return wrap.Ended{}, &OutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// localArg keeps rsync on this machine. A colon before the first slash names a host.
// The prefix also protects a leading dash and the name "-", which means stdin for a batch.
func localArg(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

func folderArg(path string) string { return localArg(path) + "/" }

func checkFile(path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return mapPath(path, "input", err)
	}
	return nil
}

func checkContent(path string) error {
	if err := checkFile(path); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return mapPath(path, "input", err)
	}
	if info.Size() == 0 {
		return coded(CodeEmptyInput, path)
	}
	return nil
}

// resolved follows a link in the last element, because rsync replaces a link instead of reading it.
func resolved(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", mapPath(path, "input", err)
	}
	return real, nil
}

// absolute resolves links before it cleans the path, so ".." after a link keeps its meaning.
func absolute(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if real, err = filepath.Abs(real); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(real)
}

// excludes turns each pattern into a rule. The rule form keeps a pattern that starts with "+ " or "!" an exclusion.
func excludes(patterns []string) ([]string, error) {
	args := []string{}
	for _, pattern := range patterns {
		if pattern == "" {
			return nil, usage("exclude", "empty --exclude pattern")
		}
		args = append(args, "--filter=- "+pattern)
	}
	return args, nil
}

func kindOf(path string) (fs.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, mapPath(path, "path", err)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, usage("path", "not a regular file or a folder")
	}
	return info, nil
}
