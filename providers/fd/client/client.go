package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// searchOutputLimit bounds the paths that one search keeps.
const searchOutputLimit = 64_000_000

// Client runs fd through sdk/wrap.
type Client struct {
	Manifest []byte
}

// Query selects entries. Its zero value matches each visible entry of the current folder.
type Query struct {
	Pattern string
	Paths   []string
	// Switches holds the long names of the fd switches to set, such as hidden.
	Switches []string
	// Values holds the fd options that take a value, in order, such as {"type", "file"}.
	Values [][2]string
}

// Found holds the sorted output of one search, and what the search could not read.
type Found struct {
	Values    []string
	Truncated bool
	// NonUTF8 counts the entries left out, because JSON cannot hold their names.
	NonUTF8      int
	SearchErrors int
	ErrorSamples []string
}

func (q Query) roots() []string {
	if len(q.Paths) == 0 {
		return []string{"."}
	}
	return q.Paths
}

// args builds the call. Each value stays in the word of its option, and the
// pattern follows "--", so no input of the caller becomes an option.
func (q Query) args(operation ...string) []string {
	args := []string{"--color=never"}
	for _, name := range q.Switches {
		args = append(args, "--"+name)
	}
	for _, option := range q.Values {
		args = append(args, "--"+option[0]+"="+option[1])
	}
	for _, root := range q.roots() {
		args = append(args, "--search-path="+root)
	}
	args = append(args, operation...)
	return append(args, "--", q.Pattern)
}

func (c Client) program(args []string, limit int) wrap.Program {
	return wrap.Program{Name: "fd", Args: args, OutputLimit: limit, Manifest: c.Manifest}
}

func (c Client) run(ctx context.Context, call provider.Call, p wrap.Program) (wrap.Ended, error) {
	ended, problem := wrap.Exec(ctx, call, p)
	if problem != nil {
		return wrap.Ended{}, &WrapOutcomeError{Outcome: *problem}
	}
	return ended, nil
}

// prepare checks the program and each search path, which fd would only skip
// with a message when another path is valid.
func (c Client) prepare(ctx context.Context, call provider.Call, q Query) error {
	if _, problem := wrap.Check(ctx, call, c.program(nil, 0)); problem != nil {
		return &WrapOutcomeError{Outcome: *problem}
	}
	for _, root := range q.roots() {
		if err := checkRoot(root); err != nil {
			return err
		}
	}
	return nil
}

func checkRoot(root string) error {
	info, err := os.Stat(root)
	if err == nil && !info.IsDir() {
		return usage("not_a_folder", root)
	}
	if err == nil {
		var dir *os.File
		if dir, err = os.Open(root); err == nil {
			return dir.Close()
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: CodePathNotFound, Reason: "path_not_found", Value: root}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: CodePermissionDenied, Reason: "permission_denied", Value: root}
	}
	return usage("not_a_folder", root)
}

// Search returns at most limit matching paths, as fd prints them. A folder ends with "/".
func (c Client) Search(ctx context.Context, call provider.Call, q Query, limit int) (Found, error) {
	return c.collect(ctx, call, q, limit)
}

// Format returns the template that fd renders for each of at most limit matches.
func (c Client) Format(ctx context.Context, call provider.Call, q Query, template string, limit int) (Found, error) {
	return c.collect(ctx, call, q, limit, "--format="+template)
}

func (c Client) collect(ctx context.Context, call provider.Call, q Query, limit int, operation ...string) (Found, error) {
	if err := c.prepare(ctx, call, q); err != nil {
		return Found{}, err
	}
	// One match over the limit shows that the answer is incomplete.
	operation = append([]string{"--print0", "--show-errors", "--max-results=" + strconv.Itoa(limit+1)}, operation...)
	ended, err := c.run(ctx, call, c.program(q.args(operation...), searchOutputLimit))
	if err != nil {
		return Found{}, err
	}
	if ended.Exit != 0 {
		return Found{}, mapStderr(ended.Stderr)
	}
	return parse(ended.Stdout, ended.Stderr, limit)
}

func parse(stdout, stderr []byte, limit int) (Found, error) {
	found := Found{Values: []string{}, ErrorSamples: []string{}}
	count, samples, known := walkErrors(stderr)
	if !known {
		return Found{}, runtimeError()
	}
	found.SearchErrors, found.ErrorSamples = count, append(found.ErrorSamples, samples...)
	if len(stdout) == 0 {
		return found, nil
	}
	text, ended := strings.CutSuffix(string(stdout), "\x00")
	if !ended {
		return Found{}, runtimeError()
	}
	values := strings.Split(text, "\x00")
	if len(values) > limit {
		found.Truncated, values = true, values[:limit]
	}
	for _, value := range values {
		if !utf8.ValidString(value) {
			found.NonUTF8++
			continue
		}
		found.Values = append(found.Values, value)
	}
	slices.Sort(found.Values)
	return found, nil
}

// Exists reports whether one entry matches, and what the search could not read.
// fd exits 1 without a match and on an error, so stderr tells them apart.
func (c Client) Exists(ctx context.Context, call provider.Call, q Query) (bool, Found, error) {
	if err := c.prepare(ctx, call, q); err != nil {
		return false, Found{}, err
	}
	ended, err := c.run(ctx, call, c.program(q.args("--quiet", "--show-errors"), 0))
	if err != nil {
		return false, Found{}, err
	}
	found, parseErr := parse(nil, ended.Stderr, 0)
	mapped := mapStderr(ended.Stderr)
	var typed *Error
	refused := errors.As(mapped, &typed) && typed.Reason != "runtime"
	if ended.Exit > 1 || parseErr != nil || ended.Exit == 1 && refused {
		return false, Found{}, mapped
	}
	return ended.Exit == 0, found, nil
}
