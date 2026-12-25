package client

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Skip reports a CSV file that duckdb does not read whole.
type Skip struct {
	Path string
	// Lines counts the lines with text that duckdb leaves out.
	Lines int
	// Quote is true when a value starts with a quote that never ends.
	Quote bool
}

// dialect is what duckdb guesses about a CSV file (sources/duckdb-review-runs.txt).
// It leaves out the first lines when their number of values differs from the rest.
// It also leaves out each line that starts with the comment character. Neither case gives a message.
type dialect struct {
	Delimiter, Quote, Comment string
	SkipRows                  int
}

const none = "(empty)"

// skip compares the guess with the file. A file that duckdb cannot guess gives no Skip, because its load fails with a message.
func (c Client) skip(ctx context.Context, call provider.Call, path string, set []string) (*Skip, error) {
	var guess []dialect
	sql := `SELECT "Delimiter", "Quote", "Comment", "SkipRows"::INTEGER AS "SkipRows" FROM sniff_csv(` + text(local(path)) + ")"
	if err := c.objects(ctx, call, Memory, path, sql, &guess); err != nil || len(guess) != 1 {
		var stopped *WrapError
		if errors.As(err, &stopped) {
			return nil, err
		}
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var r io.Reader = f
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		if r, err = gzip.NewReader(f); err != nil {
			return nil, err
		}
	}
	found := guess[0].without(set).compare(bufio.NewReader(r))
	if found.Lines == 0 && !found.Quote {
		return nil, nil
	}
	found.Path = path
	return &found, nil
}

// without drops each guess that the statement replaces with its own setting.
func (d dialect) without(set []string) dialect {
	if slices.Contains(set, "skip") {
		d.SkipRows = 0
	}
	if slices.Contains(set, "comment") {
		d.Comment = none
	}
	if slices.Contains(set, "quote") {
		d.Quote = ""
	}
	return d
}

func (d dialect) compare(r *bufio.Reader) Skip {
	var found Skip
	for number := 0; ; number++ {
		line, err := r.ReadString('\n')
		text := strings.TrimSpace(line) != ""
		if text && (number < d.SkipRows || d.Comment != none && strings.HasPrefix(line, d.Comment)) {
			found.Lines++
		}
		if d.Quote == none && (strings.HasPrefix(line, `"`) || strings.Contains(line, d.Delimiter+`"`)) {
			found.Quote = true
		}
		if err != nil {
			return found
		}
	}
}

// skips checks each CSV file of a statement.
func (c Client) skips(ctx context.Context, call provider.Call, csv settings, files []string) ([]Skip, error) {
	var found []Skip
	for _, path := range files {
		switch filepath.Ext(strings.TrimSuffix(strings.ToLower(path), ".gz")) {
		case ".csv", ".tsv", ".txt":
		default:
			continue
		}
		one, err := c.skip(ctx, call, path, csv[filepath.Clean(path)])
		if err != nil {
			return nil, err
		}
		if one != nil {
			found = append(found, *one)
		}
	}
	return found, nil
}
