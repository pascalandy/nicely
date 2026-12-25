package client

import (
	"context"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Rows is the one result set of a query.
type Rows struct {
	Columns []string         `json:"columns"`
	Rows    []map[string]any `json:"rows"`
	Count   int              `json:"row_count"`
	Skips   []Skip           `json:"-"`
}

// checkSQL refuses an empty text and a dot-command. Safe mode refuses each effect outside the database.
func checkSQL(sql string) error {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" || trimmed[0] == '.' || strings.ContainsRune(sql, 0) {
		return invalid("sql", "the text is no SQL statement")
	}
	return nil
}

// Query reads the rows of one statement. The database opens read-only, in safe mode, with only the named files.
func (c Client) Query(ctx context.Context, call provider.Call, db, sql string, files []string) (Rows, error) {
	if err := checkSQL(sql); err != nil {
		return Rows{}, err
	}
	opened, err := source(db, files)
	if err != nil {
		return Rows{}, err
	}
	csv, err := c.guard(ctx, call, sql, opened, db, files)
	if err != nil {
		return Rows{}, err
	}
	out, err := c.run(ctx, call, session{db: opened, input: db, files: files, guarded: []string{"-c", sql}})
	if err != nil {
		return Rows{}, err
	}
	res := Rows{Columns: []string{}, Rows: []map[string]any{}}
	res.Count, err = decode(newPlain(strings.NewReader(out)), func(columns []string, row map[string]any) {
		res.Columns, res.Rows = columns, append(res.Rows, row)
	})
	if err != nil {
		return Rows{}, err
	}
	res.Skips, err = c.skips(ctx, call, csv, files)
	return res, err
}
