// Package client runs task through sdk/wrap. Hooks never run, a read changes nothing, and each write runs on a private copy first.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "task"
	// answerLimit bounds the stdout that a command keeps in memory.
	answerLimit = 64_000_000
	// database is the file that holds every task of a data folder.
	database = "taskchampion.sqlite3"
	// width keeps each table row on one line. A chart needs chartWidth, because task aborts on a wide one.
	width, chartWidth = "rc.defaultwidth=2000", "rc.defaultwidth=80"
)

// Client holds the manifest that declares task.
type Client struct{ Manifest []byte }

// Place names a data folder and a config file. An empty one keeps the choice of task.
type Place struct{ Data, RC string }

func (p Place) env() map[string]string {
	// VISUAL and EDITOR never matter here, because no job opens an editor. git must never ask.
	env := map[string]string{"LC_ALL": "C", "GIT_TERMINAL_PROMPT": "0"}
	if p.Data != "" {
		env["TASKDATA"] = p.Data
	}
	if p.RC != "" {
		env["TASKRC"] = p.RC
	}
	return env
}

// fixed turns off prompts, hooks, colors, and every change that a plain read of task makes, such as new IDs.
var fixed = []string{
	"rc.verbose=nothing", "rc.confirmation=0", "rc.bulk=0", "rc.hooks=0", "rc.debug=0", "rc.nag=",
	"rc.color=0", "rc._forcecolor=0", "rc.detection=0", "rc.json.array=1", "rc.gc=0", "rc.recurrence=0",
	"rc.dependency.confirmation=0", "rc.recurrence.confirmation=no", "rc.allow.empty.filter=1", width,
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// raw runs task and gives its stdout. A later override of rc wins over a fixed one.
func (c Client) raw(ctx context.Context, call provider.Call, p Place, args ...string) (string, error) {
	ended, problem := wrap.Exec(ctx, call, wrap.Program{
		Name: program, Args: append(append([]string{}, fixed...), args...), Manifest: c.Manifest,
		OutputLimit: answerLimit, Env: p.env(),
	})
	if problem != nil {
		return "", &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return "", mapFailure(ended.Exit, string(ended.Stderr)+"\n"+string(ended.Stdout))
	}
	return string(ended.Stdout), nil
}

// text runs a command that prints text, without its escape codes.
func (c Client) text(ctx context.Context, call provider.Call, p Place, args ...string) (string, error) {
	out, err := c.raw(ctx, call, p, args...)
	return ansi.ReplaceAllString(out, ""), err
}

// read runs a command that needs an existing database.
func (c Client) read(ctx context.Context, call provider.Call, p Place, args ...string) (string, error) {
	return c.text(ctx, call, p, append([]string{"rc.exit.on.missing.db=1"}, args...)...)
}

// locate resolves the data folder, so that each later call names the same one.
func (c Client) locate(ctx context.Context, call provider.Call, p Place) (Place, error) {
	if p.RC != "" {
		if err := checkFile(p.RC); err != nil {
			return p, err
		}
	}
	if p.Data == "" {
		out, err := c.text(ctx, call, p, "_get", "rc.data.location")
		if err != nil {
			return p, err
		}
		p.Data = expand(strings.TrimSpace(out))
	}
	if p.Data == "" {
		return p, errShape
	}
	if info, err := os.Stat(p.Data); err == nil && !info.IsDir() {
		return p, invalid("data", "%s", p.Data)
	}
	if f, err := os.Open(filepath.Join(p.Data, database)); err == nil {
		_ = f.Close()
	} else if errors.Is(err, fs.ErrPermission) {
		return p, fail(CodePermissionDenied, "permission_denied", p.Data)
	}
	return p, nil
}

func expand(path string) string {
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	return path
}

// open resolves a data folder that already holds a database.
func (c Client) open(ctx context.Context, call provider.Call, p Place) (Place, error) {
	p, err := c.locate(ctx, call, p)
	if err == nil && !hasDatabase(p) {
		err = fail(CodeDataNotFound, "data_not_found", p.Data)
	}
	return p, err
}

func hasDatabase(p Place) bool {
	info, err := os.Stat(filepath.Join(p.Data, database))
	return err == nil && info.Mode().IsRegular()
}

// private runs work with a new private folder, and removes the folder afterwards.
func private(work func(dir string) error) error {
	dir, err := os.MkdirTemp("", "ncly-taskwarrior-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return work(dir)
}

// Folder gives the data folder that a call would use.
func (c Client) Folder(ctx context.Context, call provider.Call, p Place) (string, error) {
	p, err := c.locate(ctx, call, p)
	return p.Data, err
}
