// Package client runs pdfgrep through sdk/wrap, and reads its text output into typed results.
package client

import (
	"context"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// runLimit ends a search that waits, such as on a named pipe in a folder.
	runLimit = 10 * time.Minute
	// outputLimit bounds the text of one search.
	outputLimit = 16 << 20
)

// Client holds the manifest that declares pdfgrep.
type Client struct{ Manifest []byte }

func (c Client) program(r Request, args []string) wrap.Program {
	// A dot matches an accented letter only in a UTF-8 locale.
	locale := "C.UTF-8"
	if runtime.GOOS == "darwin" {
		locale = "en_US.UTF-8"
	}
	return wrap.Program{
		Name: "pdfgrep", Args: args, Manifest: c.Manifest, Input: r.Paths[0], Timeout: runLimit, OutputLimit: outputLimit,
		Env: map[string]string{"LC_ALL": locale},
	}
}

// checkPaths accepts readable files, and folders with --recursive.
func (r Request) checkPaths() error {
	for _, path := range r.Paths {
		// pdfgrep writes a name as it is, so a line break in it would look like another line.
		if strings.Contains(path, "\n") {
			return invalid("path", "a path holds a line break")
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			if !r.Recursive {
				return invalid("folder", "%s is a folder", path)
			}
			continue
		}
		if err := platform.CheckRegularInput(path); err != nil {
			return invalid("path", "%s", err)
		}
	}
	return nil
}

// Search runs one verb, and gives its whole result.
func (c Client) Search(ctx context.Context, call provider.Call, r Request) (Result, error) {
	res, err := c.run(ctx, call, r)
	if err != nil || r.Verb != "check" || res.Found {
		return res, err
	}
	// pdfgrep -q does not name a page that it cannot read, so a count names it.
	r.Verb = "count"
	counted, err := c.run(ctx, call, r)
	if err != nil {
		return res, err
	}
	if counted.total() != 0 {
		return res, errShape
	}
	res.Problems = counted.Problems
	return res, nil
}

func (c Client) run(ctx context.Context, call provider.Call, r Request) (Result, error) {
	var res Result
	args, err := r.args()
	if err != nil {
		return res, err
	}
	if err := r.checkPaths(); err != nil {
		return res, err
	}
	args = append(args, "--")
	for _, path := range r.Paths {
		args = append(args, platform.FileArg(path))
	}
	ended, problem := wrap.Exec(ctx, call, c.program(r, args))
	if problem != nil {
		return res, &WrapError{*problem}
	}
	if ended.Exit != 0 && ended.Exit != 1 {
		return res, mapFailure(ended.Exit, string(ended.Stderr), r.original)
	}
	if len(ended.Stderr) >= outputLimit {
		return res, errShape
	}
	if res, err = r.parse(string(ended.Stdout)); err != nil {
		return res, err
	}
	if res.Problems, err = r.problems(string(ended.Stderr)); err != nil {
		return res, err
	}
	matched := ended.Exit == 0
	switch r.Verb {
	case "check":
		res.Found = matched
	case "without":
		// The exit of -L also depends on files that do not open.
	default:
		if matched != (res.total() > 0) {
			return res, errShape
		}
	}
	return res, nil
}

// total counts what the result lists as a match.
func (res Result) total() int {
	total := len(res.Files)
	for _, line := range res.Lines {
		if !line.Context {
			total++
		}
	}
	for _, file := range res.Counts {
		total += file.Count
	}
	for _, page := range res.Pages {
		total += page.Count
	}
	return total
}

// Total is the number of matching lines, matches, or files of the result.
func (res Result) Total() int { return res.total() }

// FirstPage is the page of the first match. With labels, it is the label when that is a number, and 0 otherwise.
func (res Result) FirstPage() int {
	for _, line := range res.Lines {
		if line.Context {
			continue
		}
		if page, ok := number(line.Label); ok {
			return page
		}
		return line.Page
	}
	return 0
}
