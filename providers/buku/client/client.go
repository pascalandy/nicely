// Package client runs buku on local databases, and never lets it open a page.
//
// buku creates a missing database when it reads, and exits 0 for most failures. So a read gets a private copy.
// A write runs on a private copy first, and each result is read back.
package client

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/runner"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// answerLimit bounds what one run of buku can print.
const answerLimit = 64_000_000

// Client runs buku through sdk/runner, because one call runs it several times after a single check.
type Client struct {
	Manifest []byte

	path        string
	db          string
	browserHome string
}

// Bookmark is one record of a database. A deletion can give another record its index.
type Bookmark struct {
	Index int      `json:"index"`
	URL   string   `json:"url"`
	Title string   `json:"title"`
	Tags  []string `json:"tags"`
	Note  string   `json:"note"`
}

func (b Bookmark) same(o Bookmark) bool {
	return b.URL == o.URL && b.Title == o.Title && b.Note == o.Note && slices.Equal(fold(b.Tags), fold(o.Tags))
}

// fold gives tags the form that buku stores: lowercase, sorted, and unique.
func fold(tags []string) []string {
	found := []string{}
	for _, tag := range tags {
		if tag = strings.ToLower(strings.TrimSpace(tag)); tag != "" {
			found = append(found, tag)
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func bukuEnv() map[string]string {
	return map[string]string{
		"LC_ALL": "C", "PYTHONUTF8": "1", "PYTHONIOENCODING": "", "PYTHONPATH": "", "PYTHONWARNINGS": "ignore",
		"BUKU_COLORS": "", "BUKU_DEFAULT_DBDIR": "", "BUKU_CA_CERTS": "", "NO_COLOR": "1",
		"FIREFOX_PROFILE": "", "BROWSER": "", "EDITOR": "", "TMUX_PANE": "", "STY": "",
		"COLUMNS": "200",
	}
}

// checked finds buku and checks its version once.
func (c Client) checked(ctx context.Context, call provider.Call) (Client, error) {
	found, problem := wrap.Check(ctx, call, wrap.Program{Name: "buku", Manifest: c.Manifest, Env: bukuEnv()})
	if problem != nil {
		return c, &WrapError{*problem}
	}
	c.path = found.Path
	return c, nil
}

func stopped(ctx context.Context) error {
	return &WrapError{contract.Outcome{Signal: contract.StopSignal(runner.SignalOf(ctx))}}
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// run starts buku on one database. An error line that no text of allowed explains is a failure, whatever the exit is.
// Its subject names the cause for the caller, because the database is often a private copy.
func (c Client) run(ctx context.Context, database, subject string, allowed string, args ...string) (stdout string, noted bool, err error) {
	out, problems := runner.Capture{Limit: answerLimit}, runner.Capture{Limit: answerLimit}
	env := os.Environ()
	if c.browserHome != "" {
		env = browserEnv(c.browserHome)
	}
	result, err := runner.Run(ctx, runner.Program{
		Path: c.path, Args: append([]string{"--nostdin", "--np", "--nc", "--tacit", "--db=" + database}, args...),
		Stdout: &out, Stderr: &problems,
		Env: runner.Environ(env, bukuEnv()),
	})
	text := ansi.ReplaceAllString(string(problems.Bytes()), "")
	switch {
	case ctx.Err() != nil:
		return "", false, stopped(ctx)
	case err != nil:
		return "", false, err
	case out.Over():
		return "", false, errShape
	case result.Exit != 0:
		return "", false, mapFailure(text, subject)
	}
	for line := range strings.Lines(text) {
		if !strings.Contains(line, "[ERROR]") {
			continue
		}
		if allowed == "" || !strings.Contains(line, allowed) {
			return "", false, mapFailure(text, subject)
		}
		noted = true
	}
	return string(out.Bytes()), noted, nil
}

type record struct {
	Index                         *int
	URI, Title, Tags, Description *string
}

func decode(text string) ([]Bookmark, error) {
	text = strings.TrimSpace(text)
	var records []record
	if strings.HasPrefix(text, "{") {
		text = "[" + text + "]"
	}
	if json.Unmarshal([]byte(text), &records) != nil {
		return nil, errShape
	}
	found := make([]Bookmark, 0, len(records))
	for _, r := range records {
		if r.Index == nil || r.URI == nil || r.Tags == nil {
			return nil, errShape
		}
		b := Bookmark{Index: *r.Index, URL: *r.URI, Tags: []string{}}
		// An imported record without a title or a note holds null.
		if r.Title != nil {
			b.Title = *r.Title
		}
		if r.Description != nil {
			b.Note = *r.Description
		}
		for tag := range strings.SplitSeq(*r.Tags, ",") {
			if strings.TrimSpace(tag) != "" {
				b.Tags = append(b.Tags, tag)
			}
		}
		found = append(found, b)
	}
	return found, nil
}

// list reads the records of a database, or only those with the given indexes.
func (c Client) list(ctx context.Context, database, subject string, indexes ...int) ([]Bookmark, error) {
	args := []string{"-p"}
	for _, i := range indexes {
		args = append(args, strconv.Itoa(i))
	}
	text, empty, err := c.run(ctx, database, subject, "0 records", append(args, "-j")...)
	if err != nil {
		return nil, err
	}
	if empty && strings.TrimSpace(text) == "" {
		return []Bookmark{}, nil
	}
	return decode(text)
}
