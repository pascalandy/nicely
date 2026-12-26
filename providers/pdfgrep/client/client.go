// Package client runs pdfgrep through sdk/wrap, and reads its text output into typed results.
package client

import (
	"context"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	// runLimit ends a search that waits, such as on a slow disk.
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
			return invalid("path", "line_break")
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			if !r.Recursive {
				return invalid("folder", "folder", "Path", path)
			}
			special, err := r.special(path)
			if err != nil {
				return err
			}
			if special != "" {
				return invalid("special", "special", "Path", special)
			}
			continue
		}
		if err := platform.CheckRegularInput(path); err != nil {
			return invalid("path", "given", "Text", err.Error())
		}
	}
	return nil
}

// Search finds the lines with a match, and the lines around them.
func (c Client) Search(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "search"
	if !r.context() {
		return c.run(ctx, call, r)
	}
	// With context, a separator looks like a match that goes on with the line "--". A search without context has no
	// separator, so it gives the exact text of each match.
	if _, err := r.args(); err != nil {
		return Result{}, err
	}
	plain := r
	plain.Before, plain.After = "", ""
	exact, err := c.run(ctx, call, plain)
	if err != nil {
		return exact, err
	}
	res, err := c.run(ctx, call, r)
	if err != nil {
		return res, err
	}
	next := 0
	for i, line := range res.Lines {
		if line.Context {
			continue
		}
		if next == len(exact.Lines) || !sameMatch(line, exact.Lines[next]) {
			return res, errShape
		}
		res.Lines[i].Text = exact.Lines[next].Text
		next++
	}
	if next != len(exact.Lines) {
		return res, errShape
	}
	return res, nil
}

// sameMatch compares a match of both searches without its lines "--", because only those can differ.
func sameMatch(line, exact Line) bool {
	return line.File == exact.File && line.Page == exact.Page && slices.Equal(withoutDashes(line.Text), withoutDashes(exact.Text))
}

func withoutDashes(text string) []string {
	return slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return line == "--" })
}

// Matches finds only the matched texts.
func (c Client) Matches(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "matches"
	return c.run(ctx, call, r)
}

// Count counts the matches of each file.
func (c Client) Count(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "count"
	return c.run(ctx, call, r)
}

// Pages counts the matches of each page.
func (c Client) Pages(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "pages"
	return c.run(ctx, call, r)
}

// Files lists the files with a match.
func (c Client) Files(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "files"
	return c.run(ctx, call, r)
}

// Without lists the files without a match.
func (c Client) Without(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "without"
	return c.run(ctx, call, r)
}

// Check stops at the first match. pdfgrep -q does not name a page that it cannot read, so a count names it.
func (c Client) Check(ctx context.Context, call provider.Call, r Request) (Result, error) {
	r.verb = "check"
	res, err := c.run(ctx, call, r)
	if err != nil || res.Found {
		return res, err
	}
	counted, err := c.Count(ctx, call, r)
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
	switch r.verb {
	case "check":
		res.Found = matched
	case "without":
		// The exit of -L also depends on files that do not open.
	case "count":
		if matched != (res.total() > 0) || !r.complete(res.Counts) {
			return res, errShape
		}
	default:
		if matched != (res.total() > 0) {
			return res, errShape
		}
	}
	return res, nil
}

// complete reports a count for each time that the caller named a file. "-a.pdf" and "./-a.pdf" are the same file.
func (r Request) complete(counts []FileCount) bool {
	seen := map[string]int{}
	for _, count := range counts {
		seen[platform.FileArg(count.File)]++
	}
	for _, path := range r.Paths {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		file := platform.FileArg(path)
		if seen[file] == 0 {
			return false
		}
		seen[file]--
	}
	return true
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
