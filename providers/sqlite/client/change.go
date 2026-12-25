package client

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Change is a write to an existing database.
type Change struct {
	DB            string
	DryRun, Force bool
}

// Changed describes the change, or the rehearsal of it in a dry run.
type Changed struct {
	Database string `json:"database"`
	Changes  int64  `json:"changes"`
}

// Script is the SQL of the caller: a text, or a file.
type Script struct{ SQL, File string }

func (s Script) save(dir string) (string, error) {
	if s.File == "" {
		return saveScript(dir, strings.NewReader(s.SQL))
	}
	return saveScriptFile(dir, s.File)
}

func (s Script) check() error {
	if s.File != "" {
		return checkFile(s.File)
	}
	if strings.TrimSpace(s.SQL) == "" || strings.ContainsRune(s.SQL, 0) {
		return invalid("sql", "the SQL text is empty")
	}
	return nil
}

var vacuum = regexp.MustCompile(`(?i)^\s*vacuum\s*;?\s*$`)

// change runs the steps on a private copy first. A failure there leaves the database of the caller unchanged.
func (c Client) change(ctx context.Context, call provider.Call, r Change, dir string, steps []step) (Changed, error) {
	res, rehearsal := Changed{Database: r.DB}, filepath.Join(dir, "rehearsal.db")
	if err := c.snapshot(ctx, call, r.DB, rehearsal); err != nil {
		return res, ownFailure(err)
	}
	targets := []string{rehearsal, local(r.DB)}
	if r.DryRun {
		targets = targets[:1]
	}
	for _, file := range targets {
		out, err := c.run(ctx, call, session{db: file, input: r.DB, write: true, steps: steps})
		var refused *CodeError
		if errors.As(err, &refused) && refused.Code == CodeSQLWrites {
			err = fail(CodePermissionDenied, "permission_denied", r.DB)
		}
		if err != nil {
			return res, err
		}
		if res.Changes, err = value(out); err != nil {
			return res, err
		}
	}
	return res, nil
}

// Execute runs SQL that changes a database, in one transaction unless the caller turns it off.
func (c Client) Execute(ctx context.Context, call provider.Call, r Change, s Script, alone bool) (Changed, error) {
	res := Changed{Database: r.DB}
	if err := checkFile(r.DB); err != nil {
		return res, err
	}
	if err := s.check(); err != nil {
		return res, err
	}
	if !r.Force {
		return res, &OverwriteRequiredError{r.DB}
	}
	err := private(func(dir string) error {
		script, err := s.save(dir)
		if err != nil {
			return err
		}
		steps := []step{user(""), own("BEGIN IMMEDIATE"), dot(".read", script), own("COMMIT")}
		if alone {
			steps = readScript(script)
		}
		if alone && vacuum.MatchString(s.SQL) {
			// VACUUM attaches a temporary database, which safe mode refuses. This text is known, so it needs no safe mode.
			steps = []step{own("VACUUM")}
		}
		res, err = c.change(ctx, call, r, dir, valued(steps, "total_changes()"))
		return err
	})
	return res, err
}

// Restore replaces the content of a database with a checked copy of a backup.
// .restore empties the database when its source is missing, so sqlite3 never gets the path of the caller.
func (c Client) Restore(ctx context.Context, call provider.Call, r Change, backup string) (Changed, error) {
	res := Changed{Database: r.DB}
	for _, path := range []string{r.DB, backup} {
		if err := checkFile(path); err != nil {
			return res, err
		}
	}
	if err := (Target{Output: r.DB, Force: true}).distinct(backup); err != nil {
		return res, err
	}
	if !r.Force {
		return res, &OverwriteRequiredError{r.DB}
	}
	err := private(func(dir string) error {
		source := filepath.Join(dir, "source.db")
		if err := c.snapshot(ctx, call, backup, source); err != nil {
			return err
		}
		if err := c.integrity(ctx, call, source, backup); err != nil {
			return err
		}
		want, err := c.count(ctx, call, source, backup, "FROM sqlite_schema")
		if err != nil {
			return err
		}
		res, err = c.change(ctx, call, r, dir, valued([]step{dot(".restore", source)}, "SELECT count(*) FROM sqlite_schema"))
		if err == nil && res.Changes != int64(want) {
			return errShape
		}
		return err
	})
	return res, ownFailure(err)
}

// Import describes the load of a text file into a table.
type Import struct {
	Change
	Input, Table string
	Tabs         bool
	Skip         int
}

// Imported describes the loaded rows.
type Imported struct {
	Changed
	Table   string `json:"table"`
	Rows    int64  `json:"rows"`
	Created bool   `json:"created_database"`
}

func (r Import) steps() []step {
	args := []string{"--csv"}
	if r.Tabs {
		// The ascii mode reads no quotes, which a file with tabs uses as plain characters.
		args = []string{"--ascii", "--colsep", "\t", "--rowsep", "\n"}
	}
	if r.Skip > 0 {
		args = append(args, "--skip", strconv.Itoa(r.Skip))
	}
	load := dot(".import", append(args, local(r.Input), r.Table)...)
	return valued([]step{own("BEGIN IMMEDIATE"), load, own("COMMIT")}, "total_changes()")
}

// Import adds the rows of a file to a table. A missing database is a new file.
func (c Client) Import(ctx context.Context, call provider.Call, r Import) (Imported, error) {
	res := Imported{Changed: Changed{Database: r.DB}, Table: r.Table}
	if r.Table == "" || r.Table[0] == '-' || strings.ContainsRune(r.Table, 0) {
		return res, invalid("name", "bad table name")
	}
	if r.Skip < 0 {
		return res, invalid("skip", "--skip is below 0")
	}
	if err := checkFile(r.Input); err != nil {
		return res, err
	}
	var err error
	if _, missing := os.Stat(r.DB); errors.Is(missing, fs.ErrNotExist) {
		res.Created = true
		_, err = c.publish(Target{Output: r.DB, DryRun: r.DryRun}, []string{r.Input}, func(_, file string) error {
			out, err := c.run(ctx, call, session{db: file, input: r.Input, write: true, steps: r.steps()})
			if err != nil {
				return err
			}
			res.Changes, err = value(out)
			return err
		})
	} else if err = checkFile(r.DB); err == nil {
		err = private(func(dir string) error {
			res.Changed, err = c.change(ctx, call, r.Change, dir, r.steps())
			return err
		})
	}
	res.Rows = res.Changes
	return res, importFailure(err)
}

// importFailure names the line of the file that sqlite3 cannot load.
func importFailure(err error) error {
	var refused *CodeError
	if errors.As(err, &refused) && refused.Code == CodeSQLInvalid {
		return fail(CodeImportInvalid, "import_invalid", refused.Detail)
	}
	var shape *shapeError
	if !errors.As(err, &shape) {
		return err
	}
	if m := importLine.FindStringSubmatch(shape.line); m != nil {
		return fail(CodeImportInvalid, "import_invalid", "line "+m[1]+": "+m[2])
	}
	if strings.HasSuffix(shape.line, ": empty file") {
		return fail(CodeImportInvalid, "import_invalid", "the file has no row")
	}
	return err
}
