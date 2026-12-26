// Package client runs clamscan behind typed requests, results, and errors.
package client

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// Client runs clamscan through sdk/wrap.
type Client struct{ Manifest []byte }

// Options holds what each scan accepts. An empty Database selects the installed one.
type Options struct {
	Database string
	MaxBytes string
}

// Request selects the files of a scan. A folder gives its direct files, and Recursive adds its subfolders.
type Request struct {
	Options
	Paths      []string
	Recursive  bool
	AllMatches bool
}

// Report is the verdict of each file, in the order of the request.
type Report struct {
	Signatures  int
	DatabaseOld bool
	Skipped     int
	Files       []File
}

// File is the verdict of one file. Err tells why clamscan did not scan it.
type File struct {
	Path    string
	Matches []string
	Err     error
}

// Scan gives a verdict for each file of the request.
func (c Client) Scan(ctx context.Context, call provider.Call, req Request) (Report, error) {
	args, err := c.prepare(ctx, call, req.Options)
	if err != nil {
		return Report{}, err
	}
	return c.scan(ctx, call, req, args)
}

// ScanList reads the paths of a text list, one per line, and gives a verdict for each file.
func (c Client) ScanList(ctx context.Context, call provider.Call, list string, req Request) (Report, error) {
	args, err := c.prepare(ctx, call, req.Options)
	if err != nil {
		return Report{}, err
	}
	if err := checkFile("list", list); err != nil {
		return Report{}, err
	}
	text, err := os.ReadFile(list)
	if err != nil {
		return Report{}, &RuntimeError{Err: err}
	}
	for line := range strings.Lines(string(text)) {
		if line = strings.TrimRight(line, "\r\n"); line != "" {
			req.Paths = append(req.Paths, line)
		}
	}
	if len(req.Paths) == 0 {
		return Report{}, &PathError{Code: CodeNoFiles, Path: list}
	}
	return c.scan(ctx, call, req, args)
}

func (c Client) scan(ctx context.Context, call provider.Call, req Request, args []string) (Report, error) {
	files, skipped, err := expand(ctx, req.Paths, req.Recursive)
	if err != nil {
		return Report{}, err
	}
	if len(files) == 0 {
		return Report{}, &PathError{Code: CodeNoFiles, Path: req.Paths[0]}
	}
	work, remove, err := workspace()
	if err != nil {
		return Report{}, err
	}
	defer remove()
	if req.AllMatches {
		args = append(args, "--allmatch")
	}
	report, err := c.run(ctx, call, req.Options, work, files, args)
	report.Skipped = skipped
	return report, err
}

func (c Client) program(input string, args []string) wrap.Program {
	return wrap.Program{
		Name: "clamscan", Args: args, Env: map[string]string{"LC_ALL": "C"},
		OutputLimit: outputLimit, Manifest: c.Manifest, Input: input,
	}
}

// prepare checks the program and the options, and returns the arguments that they give.
func (c Client) prepare(ctx context.Context, call provider.Call, o Options) ([]string, error) {
	if _, problem := wrap.Check(ctx, call, c.program("", nil)); problem != nil {
		return nil, &WrapOutcomeError{Outcome: *problem}
	}
	// Without these flags, a file over a limit and an encrypted file read OK although clamscan did not scan them.
	args := []string{"--alert-exceeds-max", "--alert-encrypted"}
	if o.MaxBytes != "" {
		limit, err := strconv.ParseInt(o.MaxBytes, 10, 64)
		if err != nil || limit < 1 || limit > maxFileBytes {
			return nil, &UsageError{Field: "max_bytes", Detail: "invalid size limit " + provider.Display(o.MaxBytes)}
		}
		args = append(args, fmt.Sprintf("--max-filesize=%d", limit), fmt.Sprintf("--max-scansize=%d", limit*scanSizeFactor))
	}
	if o.Database == "" {
		return args, nil
	}
	info, err := os.Stat(o.Database)
	switch {
	case err != nil:
		return nil, inputError("database", o.Database, err)
	case info.IsDir():
		if _, err := os.ReadDir(o.Database); err != nil {
			return nil, inputError("database", o.Database, err)
		}
	default:
		if err := checkFile("database", o.Database); err != nil {
			return nil, err
		}
	}
	return append(args, "--database="+o.Database), nil
}

func checkFile(field, path string) error {
	if err := platform.CheckRegularInput(path); err != nil {
		return inputError(field, path, err)
	}
	return nil
}

func inputError(field, path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &PathError{Code: CodeFileNotFound, Path: path}
	case errors.Is(err, fs.ErrPermission):
		return &PathError{Code: CodePermissionDenied, Path: path}
	default:
		return &UsageError{Field: field, Detail: err.Error()}
	}
}

// signed reports whether a database holds an official signed file, which needs the installed certificates.
func signed(database string) bool {
	names := []string{database}
	if entries, err := os.ReadDir(database); err == nil {
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
	}
	return slices.ContainsFunc(names, func(name string) bool {
		return slices.Contains([]string{".cvd", ".cld", ".cud"}, strings.ToLower(filepath.Ext(name)))
	})
}

// workspace makes a private folder with a place for links, certificates, and temporary files.
func workspace() (string, func(), error) {
	dir, err := os.MkdirTemp("", "ncly-clamav-")
	if err != nil {
		return "", nil, &RuntimeError{Err: err}
	}
	remove := func() { _ = os.RemoveAll(dir) }
	for _, name := range []string{"links", "certs", "temp", "copy"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			remove()
			return "", nil, &RuntimeError{Err: err}
		}
	}
	return dir, remove, nil
}

// run scans files through numbered links, because clamscan prints a path without quotes.
func (c Client) run(ctx context.Context, call provider.Call, o Options, work string, files []File, args []string) (Report, error) {
	wd, err := os.Getwd()
	if err != nil {
		return Report{}, &RuntimeError{Err: err}
	}
	prefix := filepath.Join(work, "links") + "/"
	var list strings.Builder
	for i, file := range files {
		if file.Err != nil {
			continue
		}
		target := file.Path
		if !filepath.IsAbs(target) {
			// Join would clean a ".." that follows a symlink.
			target = wd + "/" + target
		}
		link := prefix + strconv.Itoa(i)
		if err := os.Symlink(target, link); err != nil {
			return Report{}, &RuntimeError{Err: err}
		}
		list.WriteString(link + "\n")
	}
	if list.Len() == 0 {
		return Report{Files: files}, nil
	}
	listPath := filepath.Join(work, "list")
	if err := os.WriteFile(listPath, []byte(list.String()), 0o600); err != nil {
		return Report{}, &RuntimeError{Err: err}
	}
	args = append(args, "--file-list="+listPath, "--tempdir="+filepath.Join(work, "temp"))
	if o.Database != "" && !signed(o.Database) {
		args = append(args, "--cvdcertsdir="+filepath.Join(work, "certs"))
	}
	input := ""
	if len(files) == 1 {
		input = files[0].Path
	}
	ended, problem := wrap.Exec(ctx, call, c.program(input, args))
	if problem != nil {
		return Report{}, &WrapOutcomeError{Outcome: *problem}
	}
	if err := mapStderr(o.Database, ended.Stderr); err != nil {
		return Report{}, err
	}
	report, err := parse(string(ended.Stdout), prefix, files, ended.Exit)
	if err != nil {
		return Report{}, &RuntimeError{Err: err}
	}
	if report.Signatures == 0 && ended.Exit == 2 {
		return Report{}, &RuntimeError{Err: fmt.Errorf("unmapped exit 2 before the scan")}
	}
	if report.Signatures == 0 {
		if o.Database == "" {
			return Report{}, &PathError{Code: CodeDatabaseMissing}
		}
		return Report{}, &PathError{Code: CodeInvalidDatabase, Path: o.Database}
	}
	report.DatabaseOld = strings.Contains(strings.ToLower(string(ended.Stderr)), databaseOld)
	return report, nil
}
