// Package client runs duckdb through sdk/wrap, with user SQL in safe mode and every change rehearsed on a private copy.
package client

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

const (
	program = "duckdb"
	// answerLimit bounds the stdout that a command keeps in memory.
	answerLimit = 8_000_000
	// Memory names a database without a file.
	Memory = ":memory:"
)

// Client holds the manifest that declares duckdb.
type Client struct{ Manifest []byte }

// session is one call of duckdb on one database.
type session struct {
	db    string
	input string
	write bool
	stage string
	// files stay open in safe mode, for reading and for writing. So onlySelect checks the SQL that names them.
	files []string
	// setup holds SQL and dot-commands of this package. They run before safe mode starts.
	setup []string
	// guarded holds options with SQL of the caller. Safe mode is on for all of them.
	guarded []string
}

// args builds the arguments. No session loads an extension, an init file, or the output form for agents.
func (s session) args(scratch string) []string {
	args := []string{"-no-init", "-batch", "-bail", "-no-agent", "-json"}
	if !s.write && s.db != Memory {
		args = append(args, "-readonly")
	}
	settings := "SET autoinstall_known_extensions=false; SET autoload_known_extensions=false; SET temp_directory=" + text(scratch)
	if len(s.files) > 0 {
		paths := make([]string, len(s.files))
		for i, file := range s.files {
			paths[i] = text(local(file))
		}
		settings += "; SET allowed_paths=[" + strings.Join(paths, ", ") + "]"
	}
	args = append(args, s.db, "-c", settings)
	for _, line := range s.setup {
		args = append(args, "-c", line)
	}
	if len(s.guarded) > 0 {
		args = append(append(args, "-c", ".safe_mode"), s.guarded...)
	}
	return args
}

// run gives the stdout of one session.
func (c Client) run(ctx context.Context, call provider.Call, s session) (stdout string, err error) {
	err = private(func(scratch string) error {
		p := wrap.Program{Name: program, Args: s.args(scratch), Manifest: c.Manifest, Input: s.input, OutputLimit: answerLimit, Env: map[string]string{"LC_ALL": "C", "NO_COLOR": "1"}}
		var ended wrap.Ended
		if s.stage != "" {
			res, problem, err := wrap.StreamFile(ctx, call, p, s.stage)
			if problem != nil {
				return &WrapError{*problem}
			}
			if err != nil {
				return err
			}
			ended = res
		} else {
			res, problem := wrap.Exec(ctx, call, p)
			if problem != nil {
				return &WrapError{*problem}
			}
			ended = res
		}
		stdout = string(ended.Stdout)
		// The dot-command .bail of a script lets duckdb exit 0 after a failure, so the text decides too.
		if ended.Exit != 0 || failed(string(ended.Stderr)) {
			return mapStderr(s.input, string(ended.Stderr))
		}
		return nil
	})
	return stdout, err
}

// dot builds one dot-command, and quotes each argument in the C style that duckdb reads.
func dot(name string, args ...string) string {
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`)
	var b strings.Builder
	b.WriteString(name)
	for _, a := range args {
		b.WriteString(` "` + quote.Replace(a) + `"`)
	}
	return b.String()
}

// text gives a SQL string literal.
func text(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }

// named gives a SQL identifier.
func named(value string) string { return `"` + strings.ReplaceAll(value, `"`, `""`) + `"` }

// local keeps duckdb from reading a relative path as an option, a URL, or :memory:.
// duckdb removes link/.. from a path without a look at the link, so the folder of such a path is resolved first.
func local(path string) string {
	if at := strings.LastIndex(path, "/"); slices.Contains(strings.Split(path, "/"), "..") {
		if dir, err := filepath.EvalSymlinks(path[:at+1]); err == nil {
			path = filepath.Join(dir, path[at+1:])
		}
	}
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

// checkDatabase also reads the mark of a database. Without it, duckdb opens a CSV file or a SQLite file in another way.
func checkDatabase(path string) error {
	if err := checkFile(path); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 12)
	if _, err := io.ReadFull(f, head); err != nil || string(head[8:]) != "DUCK" {
		return fail(CodeDatabaseInvalid, "database_invalid", path)
	}
	return nil
}

// source checks the database of a query and each file that the caller names. The name :memory: means no database.
func source(db string, files []string) (string, error) {
	for _, file := range files {
		if err := checkFile(file); err != nil {
			return "", err
		}
	}
	if db == Memory {
		return db, nil
	}
	return local(db), checkDatabase(db)
}

// private runs work with a new private folder, and removes the folder afterwards.
func private(work func(dir string) error) error {
	dir, err := os.MkdirTemp("", "ncly-duckdb-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	return work(dir)
}
