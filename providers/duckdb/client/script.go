package client

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Script is the SQL of the caller: a text, or a file.
type Script struct{ SQL, File string }

func (s Script) check() error {
	if s.File != "" {
		return checkFile(s.File)
	}
	if strings.TrimSpace(s.SQL) == "" || strings.ContainsRune(s.SQL, 0) {
		return invalid("sql", "the SQL text is empty")
	}
	return nil
}

// saved gives work a private copy of the script, whose last line prints a random word.
// The dot-command .exit skips the rest of a script while duckdb exits 0. Then the word is missing.
func (s Script) saved(work func(script, end string) error) error {
	return private(func(dir string) error {
		script, end := filepath.Join(dir, "ncly-script.sql"), rand.Text()
		from := io.Reader(strings.NewReader(s.SQL))
		if s.File != "" {
			f, err := os.Open(s.File)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }()
			from = f
		}
		to, err := os.OpenFile(script, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(to, io.MultiReader(from, strings.NewReader("\n;\n.print "+end+"\n")))
		if err := errors.Join(err, to.Close()); err != nil {
			return err
		}
		return work(script, end)
	})
}

// script runs a saved script, and gives what duckdb prints after its last line.
func (c Client) script(ctx context.Context, call provider.Call, s session, end string) (string, error) {
	s.write, s.setup = true, []string{".mode trash"}
	out, err := c.run(ctx, call, s)
	if err != nil {
		return "", err
	}
	_, rest, reached := strings.Cut(out, end+"\n")
	if !reached {
		return "", fail(CodeSQLInvalid, "script_stops", s.input)
	}
	return rest, nil
}

// Built describes the new database.
type Built struct {
	Written
	Tables int64 `json:"tables"`
	Rows   int64 `json:"rows"`
}

// Build makes a new database from a SQL script, such as a dump.
func (c Client) Build(ctx context.Context, call provider.Call, s Script, t Target) (Built, error) {
	res, count := Built{}, Changed{}
	if err := s.check(); err != nil {
		return res, err
	}
	var err error
	res.Written, err = c.publish(t, []string{s.File}, func(_, file string) error {
		if err := c.rebuild(ctx, call, s, file, s.File); err != nil {
			return err
		}
		sum, err := c.tally(ctx, call, file, s.File)
		if err != nil {
			return err
		}
		return c.counted(ctx, call, session{db: file, input: s.File, setup: []string{sum}}, &count)
	})
	res.Tables, res.Rows = count.Tables, count.Rows
	return res, err
}

// rebuild runs a script on a new database. The empty transaction fails when the script leaves its own one open.
func (c Client) rebuild(ctx context.Context, call provider.Call, s Script, file, input string) error {
	return s.saved(func(script, end string) error {
		_, err := c.script(ctx, call, session{db: file, input: input, guarded: []string{"-f", script, "-c", "BEGIN", "-c", "COMMIT"}}, end)
		return err
	})
}
