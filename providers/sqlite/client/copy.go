package client

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Loaded describes a database that a script made.
type Loaded struct {
	Tables  int   `json:"tables"`
	Changes int64 `json:"changes"`
}

// Copied describes a copy of a database.
type Copied struct {
	Written
	Tables int `json:"tables"`
}

// Built describes the new database of a script, or the SQL text that makes one.
type Built struct {
	Written
	Loaded
}

// scriptHead is the first part of each private script. A dot-command that ends turns safe mode on again for the rest.
// A dump of a virtual table writes sqlite_schema, which the defensive mode refuses.
const (
	scriptHead   = ".dbconfig defensive off\n"
	scriptOffset = 1
	marker       = "ncly-value:"
)

// saveScript puts the script of the caller after scriptHead in a private file.
func saveScript(dir string, r io.Reader) (string, error) {
	path := filepath.Join(dir, scriptName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(f, io.MultiReader(strings.NewReader(scriptHead), r))
	return path, errors.Join(err, f.Close())
}

func saveScriptFile(dir, from string) (string, error) {
	f, err := os.Open(from)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return saveScript(dir, bufio.NewReader(f))
}

// readScript runs a private script in safe mode. The empty transaction fails when the script leaves its own one open.
func readScript(script string) []step {
	return []step{user(""), dot(".read", script), own("BEGIN"), own("COMMIT")}
}

// valued adds a last line that proves the end of the run, and holds one number.
func valued(steps []step, expression string) []step {
	return append(steps, own(".mode list --title off"), own("SELECT "+text(marker)+" || ("+expression+")"))
}

func value(out string) (int64, error) {
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	last, found := strings.CutPrefix(lines[len(lines)-1], marker)
	n, err := strconv.ParseInt(last, 10, 64)
	if !found || err != nil {
		return 0, errShape
	}
	return n, nil
}

// load makes a private database from a private script, and checks it.
func (c Client) load(ctx context.Context, call provider.Call, script, file, input string) (Loaded, error) {
	out, err := c.run(ctx, call, session{db: file, input: input, write: true, steps: valued(readScript(script), "total_changes()")})
	if err != nil {
		return Loaded{}, err
	}
	res := Loaded{}
	if res.Changes, err = value(out); err != nil {
		return res, err
	}
	if err := c.integrity(ctx, call, file, input); err != nil {
		return res, err
	}
	res.Tables, err = c.count(ctx, call, file, input, contentTables)
	return res, err
}

// Build runs a SQL script on a new database.
func (c Client) Build(ctx context.Context, call provider.Call, script string, t Target) (Built, error) {
	var res Built
	if err := checkFile(script); err != nil {
		return res, err
	}
	var err error
	res.Written, err = c.publish(t, []string{script}, func(dir, file string) error {
		saved, err := saveScriptFile(dir, script)
		if err != nil {
			return err
		}
		res.Loaded, err = c.load(ctx, call, saved, file, script)
		return err
	})
	return res, err
}

// Backup copies a database with the backup API, and checks the copy.
func (c Client) Backup(ctx context.Context, call provider.Call, db string, t Target) (Copied, error) {
	return c.copied(ctx, call, db, t, func(_, file string) error {
		return c.snapshot(ctx, call, db, file)
	})
}

// Clone writes each row into a new database. .clone exits 0 after an error, so the content of both must be the same.
func (c Client) Clone(ctx context.Context, call provider.Call, db string, t Target) (Copied, error) {
	return c.copied(ctx, call, db, t, func(dir, file string) error {
		source := filepath.Join(dir, "source.db")
		if err := c.snapshot(ctx, call, db, source); err != nil {
			return err
		}
		if err := c.integrity(ctx, call, source, db); err != nil {
			return err
		}
		// .clone cannot copy the tables of ANALYZE, and says so on stderr.
		script := "SELECT count(*) FROM sqlite_schema WHERE name LIKE 'sqlite\\_stat%' ESCAPE '\\'"
		out, err := c.run(ctx, call, session{db: source, input: db, steps: []step{own(script)}})
		if err != nil {
			return err
		}
		if strings.TrimSpace(out) != "0" {
			steps := []step{own(".dbconfig defensive off"), own("DROP TABLE IF EXISTS sqlite_stat1"), own("DROP TABLE IF EXISTS sqlite_stat4")}
			if _, err := c.run(ctx, call, session{db: source, input: db, write: true, steps: steps}); err != nil {
				return err
			}
		}
		_, err = c.run(ctx, call, session{db: source, input: db, steps: []step{dot(".clone", file)}})
		var shape *shapeError
		if errors.As(ownFailure(err), &shape) {
			return fail(CodeCopyIncomplete, "copy_incomplete", db)
		}
		if err != nil {
			return err
		}
		return c.same(ctx, call, source, file, db)
	})
}

// copied publishes a checked copy of a database.
func (c Client) copied(ctx context.Context, call provider.Call, db string, t Target, produce func(dir, file string) error) (Copied, error) {
	var res Copied
	var err error
	res.Written, err = c.fromDatabase(ctx, call, db, t, func(dir, file string) error {
		if err := produce(dir, file); err != nil {
			return err
		}
		if err := c.integrity(ctx, call, file, db); err != nil {
			return err
		}
		res.Tables, err = c.count(ctx, call, file, db, contentTables)
		return err
	})
	return res, err
}

// same compares the rows and the schema size of two private databases.
func (c Client) same(ctx context.Context, call provider.Call, first, second, input string) error {
	var got [2]string
	var objects [2]int
	for i, file := range []string{first, second} {
		var err error
		if got[i], err = c.content(ctx, call, file, input); err != nil {
			return err
		}
		if objects[i], err = c.count(ctx, call, file, input, `FROM sqlite_schema WHERE name NOT LIKE 'sqlite\_%' ESCAPE '\'`); err != nil {
			return err
		}
	}
	if got[0] != got[1] || objects[0] != objects[1] {
		return fail(CodeCopyIncomplete, "copy_incomplete", input)
	}
	return nil
}

// Dump writes the SQL text of a database or of one table, and loads it again to compare the rows.
func (c Client) Dump(ctx context.Context, call provider.Call, db, table string, t Target) (Built, error) {
	var res Built
	if strings.HasPrefix(table, "-") {
		return res, invalid("name", "a table name cannot start with a hyphen here")
	}
	var err error
	res.Written, err = c.fromDatabase(ctx, call, db, t, func(dir, file string) error {
		source, again := filepath.Join(dir, "source.db"), filepath.Join(dir, "again.db")
		if err := c.snapshot(ctx, call, db, source); err != nil {
			return err
		}
		if err := c.integrity(ctx, call, source, db); err != nil {
			return err
		}
		var args []string
		if table != "" {
			if err := c.hasTable(ctx, call, source, db, table); err != nil {
				return err
			}
			args = append(args, strings.NewReplacer(`\`, `\\`, `_`, `\_`, `%`, `\%`).Replace(table))
		}
		if _, err := c.run(ctx, call, session{db: source, input: db, stage: file, steps: []step{dot(".dump", args...)}}); err != nil {
			return err
		}
		script, err := saveScriptFile(dir, file)
		if err != nil {
			return err
		}
		if res.Loaded, err = c.load(ctx, call, script, again, db); err != nil {
			return err
		}
		if table == "" {
			return c.same(ctx, call, source, again, db)
		}
		want, err := c.hash(ctx, call, source, db, table, 256, false)
		if err != nil {
			return err
		}
		got, err := c.hash(ctx, call, again, db, table, 256, false)
		if err == nil && got != want {
			return fail(CodeCopyIncomplete, "copy_incomplete", db)
		}
		return err
	})
	return res, err
}

// Recover writes the SQL text of what a damaged database still holds, and loads it to count the rows.
func (c Client) Recover(ctx context.Context, call provider.Call, db string, t Target) (Built, error) {
	var res Built
	var err error
	res.Written, err = c.fromDatabase(ctx, call, db, t, func(dir, file string) error {
		if _, err := c.run(ctx, call, session{db: local(db), input: db, stage: file, steps: []step{own(".recover")}}); err != nil {
			return err
		}
		script, err := saveScriptFile(dir, file)
		if err != nil {
			return err
		}
		if res.Loaded, err = c.load(ctx, call, script, filepath.Join(dir, "again.db"), db); err == nil && res.Tables == 0 {
			return fail(CodeNoResult, "no_result", t.Output)
		}
		return err
	})
	return res, err
}

// Hexdump writes the pages of a database as text, and reads the text again to compare the rows.
func (c Client) Hexdump(ctx context.Context, call provider.Call, db string, t Target) (Copied, error) {
	var res Copied
	var err error
	res.Written, err = c.fromDatabase(ctx, call, db, t, func(dir, file string) error {
		source := filepath.Join(dir, "source.db")
		if err := c.snapshot(ctx, call, db, source); err != nil {
			return err
		}
		if _, err := c.run(ctx, call, session{db: source, input: db, stage: file, steps: []step{own(".dbtotxt")}}); err != nil {
			return err
		}
		if err := checkHexdump(file); err != nil {
			return err
		}
		if res.Tables, err = c.count(ctx, call, source, db, contentTables); err != nil || res.Tables == 0 {
			return err
		}
		want, err := c.content(ctx, call, source, db)
		if err != nil {
			return err
		}
		steps := []step{dot(".open --hexdb", file), own(".sha3sum --sha3-256")}
		got, err := c.run(ctx, call, session{db: memory, input: db, write: true, steps: steps})
		if err != nil || strings.TrimSpace(got) != want {
			return errors.Join(errShape, err)
		}
		return nil
	})
	return res, err
}

func checkHexdump(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(data, []byte("| size ")) || !bytes.Contains(data[max(0, len(data)-200):], []byte("\n| end ")) {
		return errShape
	}
	return nil
}
