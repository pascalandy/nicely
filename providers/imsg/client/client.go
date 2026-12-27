// Package client reads a private Messages snapshot with imsg.
package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

type Client struct{ Manifest []byte }

type Request struct {
	Job, DB, Query string
	ChatID         int64
}

type Failure struct {
	Code    contract.Code
	Outcome *contract.Outcome
}

func (f *Failure) Error() string          { return string(f.Code) }
func failure(code contract.Code) *Failure { return &Failure{Code: code} }

func inputError(err error) *Failure {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return failure("IMSG_MISSING")
	case errors.Is(err, fs.ErrPermission):
		return failure("IMSG_ACCESS")
	default:
		return failure("IMSG_FILE")
	}
}

func prepare(call provider.Call) (Request, *Failure) {
	r := Request{Job: strings.TrimPrefix(call.Path, "imsg "), DB: call.Flags["db"], Query: call.Flags["query"]}
	if r.Job == "history" || r.Job == "group" {
		id, err := strconv.ParseInt(call.Flags["chat-id"], 10, 64)
		if err != nil || id <= 0 {
			return r, failure("IMSG_CHAT_ID")
		}
		r.ChatID = id
	}
	if r.Job == "search" && strings.TrimSpace(r.Query) == "" {
		return r, failure("IMSG_QUERY")
	}
	if err := platform.CheckRegularInput(r.DB); err != nil {
		return r, inputError(err)
	}
	// Resolve links before cleaning .. so the tool opens the file we checked.
	path, err := filepath.EvalSymlinks(r.DB)
	if err != nil {
		return r, inputError(err)
	}
	r.DB, err = filepath.Abs(path)
	if err != nil {
		return r, inputError(err)
	}
	info, err := os.Stat(r.DB)
	if err != nil {
		return r, inputError(err)
	}
	if info.Size() == 0 {
		return r, failure("IMSG_EMPTY")
	}
	return r, nil
}

// Observed diagnostics in sources/probe.txt. Keep unrecognized failures private.
var diagnostics = []struct {
	pattern string
	code    contract.Code
}{
	{"Error: unable to open database", "IMSG_ACCESS"},
	{"Chat not found:", "IMSG_UNKNOWN_CHAT"},
	{"Database schema is unreadable or does not match Messages", "IMSG_SCHEMA"},
}

func (c Client) run(ctx context.Context, call provider.Call, name string, args ...string) ([]byte, *Failure) {
	end, problem := wrap.Exec(ctx, call, wrap.Program{Name: name, Manifest: c.Manifest, Args: args, Env: map[string]string{"LC_ALL": "C"}})
	if problem != nil {
		return nil, &Failure{Outcome: problem}
	}
	if end.Exit != 0 || len(end.Stderr) > 0 {
		if name == "sqlite3" && (strings.Contains(string(end.Stderr), "database disk image is malformed") || strings.Contains(string(end.Stderr), "file is not a database")) {
			return nil, failure("IMSG_CORRUPT")
		}
		for _, d := range diagnostics {
			if strings.HasPrefix(string(end.Stderr), d.pattern) {
				return nil, failure(d.code)
			}
		}
		return nil, failure(contract.Runtime)
	}
	return end.Stdout, nil
}

func (c Client) Read(ctx context.Context, call provider.Call) (result Result, problem *Failure) {
	r, f := prepare(call)
	if f != nil {
		return Result{}, f
	}
	for _, name := range []string{"imsg", "sqlite3"} {
		if _, problem := wrap.Check(ctx, call, wrap.Program{Name: name, Manifest: c.Manifest}); problem != nil {
			return Result{}, &Failure{Outcome: problem}
		}
	}
	dir, err := os.MkdirTemp("", "imsg-")
	if err != nil {
		return Result{}, failure(contract.Runtime)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil && problem == nil {
			result, problem = Result{}, failure(contract.Runtime)
		}
	}()
	r.DB, f = c.snapshot(ctx, call, r.DB, dir)
	if f != nil {
		return Result{}, f
	}
	info, err := os.Stat(r.DB)
	if err != nil {
		return Result{}, failure(contract.Runtime)
	}
	raw, f := c.run(ctx, call, "sqlite3", "-batch", "-readonly", "-safe", "-init", "/dev/null", platform.FileArg(r.DB), "pragma integrity_check; select page_size*page_count from pragma_page_size,pragma_page_count")
	if f != nil {
		return Result{}, f
	}
	// SQLite can report ok when the last page is short or has trailing bytes.
	if string(raw) != "ok\n"+strconv.FormatInt(info.Size(), 10)+"\n" {
		return Result{}, failure("IMSG_CORRUPT")
	}
	check, f := c.fetch(ctx, call, r, "database-check")
	if f != nil || r.Job == "database-check" {
		return check, f
	}
	if r.Job == "history" {
		if _, f = c.fetch(ctx, call, r, "group"); f != nil {
			return Result{}, f
		}
	}
	return c.fetch(ctx, call, r, r.Job)
}

func (c Client) fetch(ctx context.Context, call provider.Call, r Request, job string) (Result, *Failure) {
	args := []string{job, "--db", platform.FileArg(r.DB), "--json"}
	if job == "group" || job == "history" {
		args = append(args, "--chat-id", strconv.FormatInt(r.ChatID, 10))
	}
	if job == "chats" || job == "history" {
		args = append(args, "--no-contacts")
	}
	if job == "search" {
		args = append(args, "--query="+r.Query)
	}
	// Override the upstream default of 50 without exposing another flag.
	if job == "chats" || job == "history" || job == "search" {
		args = append(args, "--limit", "2147483647")
	}
	raw, f := c.run(ctx, call, "imsg", args...)
	if f != nil {
		return Result{}, f
	}
	return decode(job, r.ChatID, raw)
}
