package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
	"golang.org/x/sys/unix"
)

type (
	Client struct{ Manifest []byte }
	Result struct {
		Count, SourceEntries int
		Report               string
	}
)

func (c Client) program() wrap.Program {
	return wrap.Program{
		Name:     "duplicity",
		Manifest: c.Manifest,
		Env: map[string]string{
			"LC_ALL":           "C",
			"TZ":               "UTC0",
			"PASSPHRASE":       "",
			"SIGN_PASSPHRASE":  "",
			"BACKEND_PASSWORD": "",
			"FTP_PASSWORD":     "",
			"PYDEVD":           "",
		},
		OutputLimit: 16 << 20,
	}
}

func (c Client) Check(ctx context.Context, call provider.Call) *contract.Outcome {
	// Duplicity probes GnuPG before it parses --no-encryption.
	if _, bad := wrap.Check(ctx, call, wrap.Program{Name: "gpg", Manifest: c.Manifest}); bad != nil {
		return bad
	}
	_, failure := wrap.Check(ctx, call, c.program())
	return failure
}

func (p Plan) arguments(cache, stage string) []string {
	args := []string{p.Operation, "--no-encryption", "--archive-dir", cache}
	repo := "file://" + p.Repository
	switch {
	case p.Retention:
		args = append(args, "--force")
		if p.Value != "" {
			args = append(args, p.Value)
		}
		return append(args, "file://"+stage)
	case p.Operation == "restore":
		if p.Time != "" {
			args = append(args, "--restore-time", p.Time)
		}
		if p.Path != "" {
			args = append(args, "--path-to-restore="+p.Path)
			stage = filepath.Join(stage, filepath.Base(p.Path))
		}
		return append(args, repo, stage)
	case p.Operation == "verify":
		return append(args, repo, p.Source)
	case p.Source != "":
		if p.Pattern != "" {
			args = append(args, "--exclude="+p.Pattern)
		}
		return append(args, "--current-time", p.Value, "--allow-source-mismatch", p.Source, "file://"+stage)
	default:
		return append(args, repo)
	}
}

// A retention command may unlink only files in the private copy.
func (c Client) Run(ctx context.Context, call provider.Call, p Plan) (Result, *contract.Outcome, error) {
	var result Result
	parent := ""
	if p.Output != "" {
		parent = filepath.Dir(p.Output)
	}
	work, err := os.MkdirTemp(parent, ".ncly-duplicity-")
	if err != nil {
		return result, nil, err
	}
	defer func() { _ = os.RemoveAll(work) }()
	xdgCache := filepath.Join(work, "xdg-cache")
	xdgConfig := filepath.Join(work, "xdg-config")
	gnupg := filepath.Join(work, "gnupg")
	for _, dir := range []string{xdgCache, xdgConfig, gnupg} {
		if err = os.Mkdir(dir, 0o700); err != nil {
			return result, nil, err
		}
	}
	stage := filepath.Join(work, "result")
	if p.Output != "" {
		err = os.Mkdir(stage, 0o700)
		if err == nil && p.Operation != "restore" {
			err = os.CopyFS(stage, os.DirFS(p.Repository))
		}
		if err != nil {
			return result, nil, err
		}
	}
	program := c.program()
	program.Env["HOME"] = work
	program.Env["TMPDIR"] = work
	program.Env["TEMP"] = work
	program.Env["TMP"] = work
	program.Env["XDG_CACHE_HOME"] = xdgCache
	program.Env["XDG_CONFIG_HOME"] = xdgConfig
	program.Env["GNUPGHOME"] = gnupg
	program.Args = p.arguments(filepath.Join(work, "cache"), stage)
	ended, failure := wrap.Exec(ctx, call, program)
	if failure != nil {
		return result, failure, nil
	}
	if ended.Exit != 0 || strings.TrimSpace(string(ended.Stderr)) != "" {
		return result, nil, mapStderr(ended.Stderr)
	}
	text := strings.TrimSpace(string(ended.Stdout))
	const end = "Duplicity backup complete."
	if !strings.HasSuffix(text, end) {
		return result, nil, errFailed
	}
	if p.Output == "" {
		result, err = report(p.Operation, strings.TrimSuffix(text, end))
		if err == nil && p.Operation == "verify" {
			failure, err = checkContents(ctx, call, program, work, p.Repository, p.Source)
			return result, failure, err
		}
		return result, nil, err
	}
	entries, err := os.ReadDir(stage)
	if err != nil {
		return result, nil, err
	}
	result.Count = len(entries)
	if p.Source != "" {
		match := sourceCount.FindStringSubmatch(text)
		if len(match) != 2 || !strings.Contains(text, "\nErrors 0\n") || result.Count == 0 {
			return result, nil, errFailed
		}
		result.SourceEntries, err = strconv.Atoi(match[1])
		if err != nil {
			return result, nil, errFailed
		}
	}
	if p.Source != "" && p.Pattern == "" {
		bad, err := checkContents(ctx, call, program, work, stage, p.Source)
		if bad != nil || err != nil {
			return result, bad, err
		}
	}
	if p.Operation == "restore" && p.Path != "" && result.Count != 1 {
		return result, nil, errFailed
	}
	if err = privateTree(ctx, stage); err != nil {
		return result, nil, err
	}
	if err = publishDir(stage, work, p); err != nil {
		return result, nil, err
	}
	return result, nil, nil
}

func publishDir(stage, work string, p Plan) error {
	if !p.Replace {
		if err := os.Mkdir(p.Output, 0o700); errors.Is(err, fs.ErrExist) {
			return ErrOccupied
		} else if err != nil {
			return err
		}
		// stagedreplace: The preceding exclusive mkdir reserves the empty output directory.
		if err := unix.Rename(stage, p.Output); err != nil {
			_ = os.Remove(p.Output)
			return err
		}
		return nil
	}
	current, err := os.Lstat(p.Output)
	if err != nil || current.Mode().Type() != fs.ModeDir || !platform.Unchanged(p.Before, current) {
		return ErrOccupied
	}
	old := filepath.Join(work, "old")
	// stagedreplace: Replacement was authorized and p.Output is unchanged since preparation; park it in work for rollback.
	if err := unix.Rename(p.Output, old); err != nil {
		return err
	}
	// stagedreplace: Move the verified staged directory into the vacated authorized destination.
	if err := unix.Rename(stage, p.Output); err != nil {
		// stagedreplace: Roll back the original directory when replacing p.Output fails.
		_ = unix.Rename(old, p.Output)
		return err
	}
	return nil
}

var (
	sourceCount = regexp.MustCompile(`(?m)^SourceFiles ([0-9]+)$`)
	sets        = regexp.MustCompile(`(?m)^Number of contained backup sets: ([0-9]+)$`)
	compared    = regexp.MustCompile(`(?m)^Verify complete: ([0-9]+) file\(s\) compared, 0 difference\(s\) found\.$`)
	entry       = regexp.MustCompile(`(?m)^[A-Z][a-z]{2} [A-Z][a-z]{2} [ 0-9][0-9] [0-9]{2}:[0-9]{2}:[0-9]{2} [0-9]{4} (.+)$`)
)

func report(op, text string) (Result, error) {
	var r Result
	if op == "list-current-files" {
		var paths []string
		for _, m := range entry.FindAllStringSubmatch(text, -1) {
			paths = append(paths, m[1])
		}
		if len(paths) == 0 {
			return r, errFailed
		}
		return Result{Count: len(paths), Report: strings.Join(paths, "\n")}, nil
	}
	pattern := sets
	if op == "verify" {
		pattern = compared
	}
	matches := pattern.FindAllStringSubmatch(text, -1)
	if len(matches) == 0 {
		return r, errFailed
	}
	for _, m := range matches {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return r, errFailed
		}
		r.Count += n
	}
	r.Report = strings.TrimSpace(text)
	return r, nil
}

// Check the bytes before publishing a backup. An incremental run can
// otherwise miss a change within the previous modification second.
func checkContents(ctx context.Context, call provider.Call, program wrap.Program, work, repo, source string) (*contract.Outcome, error) {
	restore := Plan{Operation: "restore", Repository: repo}
	target := filepath.Join(work, "recovered")
	program.Args = restore.arguments(filepath.Join(work, "cache"), target)
	recovered, bad := wrap.Exec(ctx, call, program)
	if bad != nil {
		return bad, nil
	}
	if recovered.Exit != 0 || strings.TrimSpace(string(recovered.Stderr)) != "" || !strings.HasSuffix(strings.TrimSpace(string(recovered.Stdout)), "Duplicity backup complete.") {
		return nil, mapStderr(recovered.Stderr)
	}
	return nil, compare(ctx, target, source)
}

// Duplicity reapplies archived modes even under umask 077. Restrict the
// staged tree to owner permissions before publication without changing symlink targets.
func privateTree(ctx context.Context, stage string) error {
	return filepath.WalkDir(stage, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return errFailed
		}
		return os.Chmod(path, info.Mode().Perm()&0o700)
	})
}
