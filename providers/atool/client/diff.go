package client

import (
	"context"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Comparison holds the difference between two archives as diff prints it.
type Comparison struct {
	Text                         string
	Changed, OnlyFirst, OnlyLast int
	Added, Removed               int
}

var (
	made = regexp.MustCompile(`(?m)^mkdir (Unpack-\d{4})$`)
	hunk = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)
)

// Diff compares the content of two archives. It extracts each one first, because atool hides a failed diff.
func (c Client) Diff(ctx context.Context, call provider.Call, first, last string) (Comparison, error) {
	var res Comparison
	if err := c.Check(ctx, call); err != nil {
		return res, err
	}
	if err := c.helpers(ctx, call, "diff"); err != nil {
		return res, err
	}
	work, err := workFolder(os.TempDir())
	if err != nil {
		return res, err
	}
	defer removeTree(work)
	var paths []string
	noisy := false
	for _, path := range []string{first, last} {
		a, err := c.open(ctx, call, path, "")
		if err != nil {
			return res, err
		}
		dir, err := os.MkdirTemp(work, "check-")
		if err != nil {
			return res, err
		}
		if _, err := c.unpack(ctx, call, a, ExtractRequest{Direct: true}, dir); err != nil {
			return res, err
		}
		paths = append(paths, a.abs)
		noisy = noisy || strings.HasSuffix(a.f.name, "7z") || a.f.name == "rar"
	}
	err = within(work, func() error {
		res.Text, err = c.difference(ctx, call, first, paths, noisy)
		return err
	})
	res.count()
	return res, err
}

// difference runs atool with --explain, whose first two lines name the two private folders in order.
func (c *Client) difference(ctx context.Context, call provider.Call, input string, paths []string, noisy bool) (string, error) {
	ended, err := c.start(ctx, call, input, nil, "--diff", "--explain", "--quiet", "--option=args_diff=-ru --no-dereference", "--", paths[0], paths[1])
	if err != nil {
		return "", err
	}
	messages := string(ended.Stderr)
	names := made.FindAllStringSubmatch(messages, -1)
	if ended.Exit != 0 || len(names) != 2 || strings.Contains(messages, "\ndiff: ") {
		return "", errShape(input, "diff failed")
	}
	text := string(ended.Stdout)
	start := regexp.MustCompile(`(?m)^(diff -ru --no-dereference|Only in|---|Binary files|File|Symbolic links) "?Unpack-`).FindStringIndex(text)
	switch {
	case start != nil && (noisy || start[0] == 0):
		text = text[start[0]:]
	case noisy:
		// Only 7z and unrar wrote here, about their own work.
		text = ""
	case text != "":
		return "", errShape(input, "unexpected output of diff")
	}
	clean := strings.NewReplacer(names[0][1], "first", names[1][1], "second", "diff -ru --no-dereference ", "diff -ru ")
	return clean.Replace(text), nil
}

// count reads the hunks by their size, so a changed line that looks like a header stays a line.
func (r *Comparison) count() {
	size := func(text string) int {
		if n, err := strconv.Atoi(text); err == nil {
			return n
		}
		return 1
	}
	before, after := 0, 0
	for line := range strings.SplitSeq(r.Text, "\n") {
		at := hunk.FindStringSubmatch(line)
		switch {
		case before+after > 0:
			switch {
			case strings.HasPrefix(line, "+"):
				r.Added++
				after--
			case strings.HasPrefix(line, "-"):
				r.Removed++
				before--
			case strings.HasPrefix(line, " "):
				before, after = before-1, after-1
			}
		case at != nil:
			before, after = size(at[1]), size(at[2])
		case strings.HasPrefix(line, "Only in first"):
			r.OnlyFirst++
		case strings.HasPrefix(line, "Only in second"):
			r.OnlyLast++
		case strings.HasPrefix(line, "--- "), strings.HasPrefix(line, "Binary files "), strings.HasPrefix(line, "File "), strings.HasPrefix(line, "Symbolic links "):
			r.Changed++
		}
	}
}
