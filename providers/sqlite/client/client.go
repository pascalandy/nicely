// Package client runs sqlite3 through sdk/wrap, with user SQL in safe mode and every write rehearsed on a private copy.
package client

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "sqlite3"
	// answerLimit bounds the stdout that a command keeps in memory.
	answerLimit = 8_000_000
	// memory names a database without a file.
	memory = ":memory:"
)

// Client holds the manifest that declares sqlite3.
type Client struct{ Manifest []byte }

// step is one argument after the database: SQL of the caller, or a dot-command or SQL of this package.
type step struct {
	text string
	user bool
}

func own(text string) step  { return step{text: text} }
func user(text string) step { return step{text: text, user: true} }

// session is one call of sqlite3 on one database.
type session struct {
	db    string
	input string
	write bool
	json  bool
	stage string
	steps []step
}

// args builds the arguments. With user SQL, safe mode is on, and a nonce suspends it for each dot-command of this package.
func (s session) args() []string {
	args := []string{"-noinit", "-batch", "-bail"}
	safe, nonce := false, rand.Text()
	for _, st := range s.steps {
		safe = safe || st.user
	}
	if safe {
		args = append(args, "-safe", "-nonce", nonce)
	}
	if !s.write {
		args = append(args, "-readonly")
	}
	if s.json {
		args = append(args, "-json")
	}
	args = append(args, "-cmd", ".timeout 5000", s.db)
	for _, st := range s.steps {
		if safe && !st.user && strings.HasPrefix(st.text, ".") {
			args = append(args, ".nonce "+nonce)
		}
		args = append(args, st.text)
	}
	return args
}

// run gives the stdout of one session. sqlite3 can exit 0 after a failure, so any text on stderr is a failure too.
func (c Client) run(ctx context.Context, call provider.Call, s session) (string, error) {
	p := wrap.Program{Name: program, Args: s.args(), Manifest: c.Manifest, Input: s.input, OutputLimit: answerLimit, Env: map[string]string{"LC_ALL": "C"}}
	var ended wrap.Ended
	if s.stage != "" {
		res, problem, err := wrap.StreamFile(ctx, call, p, s.stage)
		if problem != nil {
			return "", &WrapError{*problem}
		}
		if err != nil {
			return "", err
		}
		ended = res
	} else {
		res, problem := wrap.Exec(ctx, call, p)
		if problem != nil {
			return "", &WrapError{*problem}
		}
		ended = res
	}
	if ended.Exit != 0 || len(ended.Stderr) > 0 {
		return "", mapStderr(s.input, string(ended.Stderr))
	}
	return string(ended.Stdout), nil
}

// dot builds one dot-command, and quotes each argument in the C style that sqlite3 reads.
func dot(name string, args ...string) step {
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`)
	var b strings.Builder
	b.WriteString(name)
	for _, a := range args {
		b.WriteString(` "` + quote.Replace(a) + `"`)
	}
	return own(b.String())
}

// text gives a SQL string literal.
func text(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }

// local keeps sqlite3 from reading a relative path as an option, a URI, a pipe, or :memory:.
func local(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return "./" + path
}

// checkFile accepts an existing regular file that this user can read.
func checkFile(path string) error {
	err := platform.CheckRegularInput(path)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fail(CodeFileNotFound, "file_not_found", path)
	case errors.Is(err, fs.ErrPermission):
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	return invalid("input", "%s", err)
}

// private runs work with a new private folder, and removes the folder afterwards.
func private(work func(dir string) error) error {
	dir, err := os.MkdirTemp("", "ncly-sqlite-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return work(dir)
}

// snapshot copies a database to a private file with the backup API, which waits for other writers.
func (c Client) snapshot(ctx context.Context, call provider.Call, db, copied string) error {
	_, err := c.run(ctx, call, session{db: local(db), input: db, steps: []step{dot(".backup", copied)}})
	return err
}

// integrity refuses a database that the check of SQLite finds damaged.
func (c Client) integrity(ctx context.Context, call provider.Call, file, input string) error {
	out, err := c.run(ctx, call, session{db: file, input: input, steps: []step{own("PRAGMA integrity_check(1)")}})
	if err == nil && strings.TrimSpace(out) != "ok" {
		return fail(CodeDatabaseInvalid, "database_invalid", input)
	}
	return err
}
