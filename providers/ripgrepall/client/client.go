// Package client runs ripgrep-all on local files with a private configuration and cache.
package client

import (
	"context"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Client holds the manifest that declares the programs.
type Client struct{ Manifest []byte }

// Entry is one matching line, or one file with its count.
type Entry struct {
	Path  string  `json:"path"`
	Line  *int    `json:"line,omitempty"`
	Text  *string `json:"text,omitempty"`
	Count *int    `json:"count,omitempty"`
	// raw is the path as the system has it. Path replaces what is not UTF-8.
	raw string
}

// Totals is the summary of a search.
type Totals struct{ Lines, Matches, Files, Bytes int }

// Found is the answer of a search. Skipped lists the files that it did not read in full.
type Found struct {
	Count   int
	Entries []Entry
	Totals  *Totals
	Skipped []Skip
}

// Search gives each matching line.
func (c Client) Search(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	return c.find(ctx, call, pattern, path, events(true), "--json", "--line-number")
}

// Stats gives the totals of a search.
func (c Client) Stats(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	return c.find(ctx, call, pattern, path, events(false), "--json", "--stats")
}

// Count gives the number of matching lines of each file.
func (c Client) Count(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	return c.find(ctx, call, pattern, path, counts, "--count", "--null")
}

// Occurrences gives the number of matches of each file.
func (c Client) Occurrences(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	return c.find(ctx, call, pattern, path, counts, "--count-matches", "--null")
}

// Matching gives the files with a match.
func (c Client) Matching(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	return c.find(ctx, call, pattern, path, paths, "--files-with-matches", "--null")
}

// Unmatched gives the files without a match.
func (c Client) Unmatched(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	found, err := c.find(ctx, call, pattern, path, rest, "--files-without-match", "--null")
	// Nobody knows whether a file that was not read in full has a match.
	found.Entries = slices.DeleteFunc(found.Entries, func(e Entry) bool {
		return slices.ContainsFunc(found.Skipped, func(s Skip) bool { return s.Path == e.Path })
	})
	found.Count = len(found.Entries)
	return found, err
}

// Exists gives the count 1 when one file has a match.
func (c Client) Exists(ctx context.Context, call provider.Call, pattern, path string) (Found, error) {
	found, err := c.find(ctx, call, pattern, path, quiet, "--quiet")
	if found.Count > 0 {
		// ripgrep stops at the first match, so the other files do not matter.
		found.Skipped = nil
	}
	return found, err
}

// Files gives the files that a search would read.
func (c Client) Files(ctx context.Context, call provider.Call, path string) (Found, error) {
	s, done, err := c.open(ctx, call, path, "rga", "rg")
	if err != nil {
		return Found{}, err
	}
	defer done()
	return s.collect(paths, "--files", "--null", "--", platform.FileArg(path))
}

// Adapters gives the names of the extractors.
func (c Client) Adapters(ctx context.Context, call provider.Call) ([]string, error) {
	return ask(ctx, c, call, adapters, []string{"rga"}, "--rga-list-adapters")
}

// Types gives the file types of ripgrep with their patterns.
func (c Client) Types(ctx context.Context, call provider.Call) ([]string, error) {
	return ask(ctx, c, call, types, []string{"rga", "rg"}, "--type-list")
}

// Schema gives the JSON Schema of the configuration file of ripgrep-all.
func (c Client) Schema(ctx context.Context, call provider.Call) (map[string]any, error) {
	return ask(ctx, c, call, schema, []string{"rga"}, "--rga-print-config-schema")
}

func ask[T any](ctx context.Context, c Client, call provider.Call, decode func(string) (T, bool), programs []string, args ...string) (T, error) {
	var none T
	s, done, err := c.open(ctx, call, "", programs...)
	if err != nil {
		return none, err
	}
	defer done()
	end, err := s.exec("rga", args...)
	if err != nil {
		return none, err
	}
	if end.Exit != 0 || len(end.Stderr) > 0 {
		return none, &WrapError{end.Failed()}
	}
	value, ok := decode(string(end.Stdout))
	if !ok {
		return none, &WrapError{end.Malformed()}
	}
	return value, nil
}

func (c Client) find(ctx context.Context, call provider.Call, pattern, path string, decode decoder, args ...string) (Found, error) {
	s, done, err := c.open(ctx, call, path, "rga", "rg", "pandoc", "pdftotext", "ffmpeg", "ffprobe")
	if err != nil {
		return Found{}, err
	}
	defer done()
	// ripgrep has many texts for a bad pattern, so it reads the pattern alone first, on an empty file.
	end, err := s.exec("rg", "--no-config", "--regexp="+pattern, "--", s.dir+"/empty")
	if err != nil {
		return Found{}, err
	}
	if end.Exit > 1 {
		return Found{}, &PatternError{strings.TrimPrefix(strings.TrimSpace(string(end.Stderr)), "rg: ")}
	}
	if err := s.prepareCache(); err != nil {
		return Found{}, err
	}
	found, err := s.collect(decode, append(args, "--with-filename", "--regexp="+pattern, "--", platform.FileArg(path))...)
	if err != nil {
		return found, err
	}
	if found.Count > 0 && slices.Contains(args, "--quiet") {
		return found, nil
	}
	if err := s.addCutVideos(&found); err != nil {
		return Found{}, err
	}
	if s.single && len(found.Skipped) > 0 {
		return Found{}, &UnreadableError{found.Skipped[0]}
	}
	return found, nil
}
