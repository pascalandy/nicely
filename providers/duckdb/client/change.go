package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

// Change is a write to an existing database.
type Change struct {
	DB            string
	DryRun, Force bool
}

// Changed describes the database after the change, or after the rehearsal of a dry run.
type Changed struct {
	Database string `json:"database"`
	Tables   int64  `json:"tables"`
	Rows     int64  `json:"rows"`
}

// checkWritable refuses a database that this user can only read.
func checkWritable(path string) error {
	if err := checkDatabase(path); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrPermission) {
		return fail(CodePermissionDenied, "permission_denied", path)
	}
	if err != nil {
		return err
	}
	return f.Close()
}

// rehearse gives work a private copy of a database and of its log. duckdb first proves that no other program writes to it.
func (c Client) rehearse(ctx context.Context, call provider.Call, db string, work func(copied string) error) error {
	if err := checkWritable(db); err != nil {
		return err
	}
	if _, err := c.run(ctx, call, session{db: local(db), input: db, setup: []string{"SELECT 1"}}); err != nil {
		return ownFailure(err)
	}
	return private(func(dir string) error {
		// The copy keeps the name of the file, because SQL can use it as the name of the database.
		copied := filepath.Join(dir, filepath.Base(db))
		before, err := os.Stat(db)
		if err != nil {
			return err
		}
		if _, err := copyFile(db, copied); err != nil {
			return err
		}
		if _, err := copyFile(db+logSuffix, copied+logSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		after, err := os.Stat(db)
		if err != nil || !platform.Unchanged(before, after) {
			return fail(CodeDatabaseLocked, "database_locked", db)
		}
		return work(copied)
	})
}

// tally builds the statement that counts the tables of a database and all of their rows.
func (c Client) tally(ctx context.Context, call provider.Call, file, input string) (string, error) {
	var tables []struct{ S, T string }
	err := c.objects(ctx, call, file, input, `SELECT schema_name AS "S", table_name AS "T" FROM duckdb_tables() WHERE NOT internal ORDER BY ALL`, &tables)
	rows := []string{"0"}
	for _, t := range tables {
		rows = append(rows, "(SELECT count(*) FROM "+named(t.S)+"."+named(t.T)+")")
	}
	return "SELECT count(*) AS tables, (" + strings.Join(rows, " + ") + ")::BIGINT AS rows FROM duckdb_tables() WHERE NOT internal", err
}

// Execute runs SQL that changes a database, in one transaction.
func (c Client) Execute(ctx context.Context, call provider.Call, r Change, s Script) (Changed, error) {
	res := Changed{Database: r.DB}
	if err := s.check(); err != nil {
		return res, err
	}
	if err := checkWritable(r.DB); err != nil {
		return res, err
	}
	if !r.Force {
		return res, &OverwriteRequiredError{r.DB}
	}
	err := c.rehearse(ctx, call, r.DB, func(copied string) error {
		return s.saved(func(script, end string) error {
			steps := []string{"-c", "BEGIN", "-f", script, "-c", "COMMIT"}
			// The rehearsal finds a script that fails or stops early. Only then does duckdb open the database of the caller.
			if _, err := c.script(ctx, call, session{db: copied, input: r.DB, guarded: steps}, end); err != nil {
				return err
			}
			count, err := c.tally(ctx, call, copied, r.DB)
			if err != nil {
				return err
			}
			if r.DryRun {
				return c.counted(ctx, call, session{db: copied, input: r.DB, setup: []string{count}}, &res)
			}
			out, err := c.script(ctx, call, session{db: local(r.DB), input: r.DB, guarded: append(steps, "-c", ".mode json", "-c", count)}, end)
			if err != nil {
				return err
			}
			return readCount(out, &res)
		})
	})
	return res, err
}

func (c Client) counted(ctx context.Context, call provider.Call, s session, res *Changed) error {
	out, err := c.run(ctx, call, s)
	if err != nil {
		return ownFailure(err)
	}
	return readCount(out, res)
}

func readCount(out string, res *Changed) error {
	var got []struct{ Tables, Rows int64 }
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 {
		return errors.Join(errShape, err)
	}
	res.Tables, res.Rows = got[0].Tables, got[0].Rows
	return nil
}

// Import describes the load of a data file into a table.
type Import struct {
	Change
	Input, Table, Format string
}

// Imported describes the loaded rows.
type Imported struct {
	Database        string `json:"database"`
	Table           string `json:"table"`
	Rows            int64  `json:"rows"`
	CreatedTable    bool   `json:"created_table"`
	CreatedDatabase bool   `json:"created_database"`
}

func (r Import) check() error {
	if r.Table == "" || r.Table[0] == '-' || strings.ContainsRune(r.Table, 0) {
		return invalid("name", "bad table name")
	}
	if err := checkFile(r.Input); err != nil {
		return err
	}
	// duckdb reads these characters as a pattern, which can select other files.
	if strings.ContainsAny(r.Input, "*?[{") {
		return invalid("glob", "the path holds a pattern character")
	}
	info, err := os.Stat(r.Input)
	if err == nil && info.Size() == 0 {
		return fail(CodeImportInvalid, "import_invalid", "the file is empty")
	}
	return err
}

// load runs .import between two counts. Without --ignore_errors, that command drops each bad row and exits 0.
func (c Client) load(ctx context.Context, call provider.Call, r Import, file string, existed bool) (int64, error) {
	args := []string{"--" + r.Format}
	if r.Format != "parquet" {
		args = append(args, "--ignore_errors", "false")
	}
	count := "SELECT count(*) AS n FROM " + named(r.Table)
	setup := []string{"BEGIN", dot(".import", append(args, local(r.Input), r.Table)...), "COMMIT", count}
	if existed {
		setup = append([]string{count}, setup...)
	}
	out, err := c.run(ctx, call, session{db: file, input: r.DB, write: true, setup: setup})
	if err != nil {
		return 0, ownFailure(err)
	}
	var counts []int64
	for d := json.NewDecoder(strings.NewReader(out)); ; {
		var got []struct{ N int64 }
		if err := d.Decode(&got); errors.Is(err, io.EOF) {
			break
		} else if err != nil || len(got) != 1 {
			return 0, errors.Join(errShape, err)
		}
		counts = append(counts, got[0].N)
	}
	switch {
	case existed && len(counts) == 2 && counts[1] >= counts[0]:
		return counts[1] - counts[0], nil
	case !existed && len(counts) == 1:
		return counts[0], nil
	}
	return 0, errShape
}

// Import adds the rows of a file to a table. A missing database is a new file.
func (c Client) Import(ctx context.Context, call provider.Call, r Import) (Imported, error) {
	res := Imported{Database: r.DB, Table: r.Table}
	if err := r.check(); err != nil {
		return res, err
	}
	if r.Format == "csv" {
		switch skip, err := c.skip(ctx, call, r.Input, nil); {
		case err != nil:
			return res, err
		case skip != nil && skip.Quote:
			return res, fail(CodeImportInvalid, "import_quote", r.Input)
		case skip != nil:
			return res, fail(CodeImportInvalid, "import_skips", strconv.Itoa(skip.Lines))
		}
	}
	if _, err := os.Stat(r.DB); errors.Is(err, fs.ErrNotExist) {
		res.CreatedTable, res.CreatedDatabase = true, true
		_, err = c.publish(Target{Output: r.DB, DryRun: r.DryRun}, []string{r.Input}, func(_, file string) (err error) {
			res.Rows, err = c.load(ctx, call, r, file, false)
			return err
		})
		var taken *OverwriteRequiredError
		if errors.As(err, &taken) {
			// The database was missing, and import has no --force.
			err = fail(CodeOutputConflict, "output_conflict", r.DB)
		}
		return res, err
	}
	err := c.rehearse(ctx, call, r.DB, func(copied string) error {
		var found []struct{ N int }
		err := c.objects(ctx, call, copied, r.DB, "SELECT count(*) AS n FROM duckdb_tables() WHERE schema_name = 'main' AND lower(table_name) = lower("+text(r.Table)+")", &found)
		if err != nil || len(found) != 1 {
			return errors.Join(errShape, err)
		}
		res.CreatedTable = found[0].N == 0
		if res.Rows, err = c.load(ctx, call, r, copied, !res.CreatedTable); err != nil || r.DryRun {
			return err
		}
		res.Rows, err = c.load(ctx, call, r, local(r.DB), !res.CreatedTable)
		return err
	})
	return res, err
}
