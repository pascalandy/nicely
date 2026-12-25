package client

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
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

// onlySelect lets the parser of duckdb prove that a text is one SELECT statement. With a named file, COPY could replace that file.
func (c Client) onlySelect(ctx context.Context, call provider.Call, sql string, files []string) error {
	if len(files) == 0 {
		return nil
	}
	var got []struct {
		J struct {
			Error      bool              `json:"error"`
			Type       string            `json:"error_type"`
			Message    string            `json:"error_message"`
			Statements []json.RawMessage `json:"statements"`
		}
	}
	if err := c.objects(ctx, call, Memory, files[0], "SELECT json_serialize_sql("+text(sql)+`) AS "J"`, &got); err != nil {
		return err
	}
	switch {
	case len(got) != 1:
		return errShape
	case got[0].J.Error && got[0].J.Type == "parser":
		return fail(CodeSQLInvalid, "sql_invalid", "Parser Error: "+got[0].J.Message)
	case got[0].J.Error:
		return fail(CodeSQLUnsafe, "sql_select", files[0])
	case len(got[0].J.Statements) != 1:
		return invalid("sql", "the text holds more than one statement")
	}
	var tree any
	if err := json.Unmarshal(got[0].J.Statements[0], &tree); err != nil {
		return errors.Join(errShape, err)
	}
	if !reads(tree) {
		return fail(CodeSQLUnsafe, "sql_select", files[0])
	}
	return nil
}

// runsText is the one function that runs a statement which the parser does not see.
const runsText = "json_execute_serialized_sql"

// readNodes lists the parts of a statement that change nothing. WITH also takes COPY, INSERT, UPDATE and DELETE.
var readNodes = []string{"SELECT_NODE", "SET_OPERATION_NODE", "RECURSIVE_CTE_NODE", "CTE_NODE"}

// reads walks the tree of a statement, and accepts only known nodes.
func reads(tree any) bool {
	switch t := tree.(type) {
	case []any:
		return !slices.ContainsFunc(t, func(child any) bool { return !reads(child) })
	case map[string]any:
		if kind, ok := t["type"].(string); ok && strings.HasSuffix(kind, "_NODE") && !slices.Contains(readNodes, kind) {
			return false
		}
		if name, ok := t["function_name"].(string); ok && strings.EqualFold(name, runsText) {
			return false
		}
		for _, child := range t {
			if !reads(child) {
				return false
			}
		}
	}
	return true
}

// ownViews refuses a database whose view or macro runs a text, which could write to a named file.
func (c Client) ownViews(ctx context.Context, call provider.Call, opened, db string, files []string) error {
	if len(files) == 0 || opened == Memory {
		return nil
	}
	var found []struct{ N int }
	err := c.objects(ctx, call, opened, db, `SELECT count(*) AS "N" FROM (SELECT sql AS s FROM duckdb_views() WHERE NOT internal
		UNION ALL SELECT macro_definition FROM duckdb_functions() WHERE NOT internal) WHERE contains(lower(s), `+text(runsText)+")", &found)
	if err != nil || len(found) != 1 {
		return errors.Join(errShape, err)
	}
	if found[0].N > 0 {
		return fail(CodeSQLUnsafe, "sql_select", files[0])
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
	if err := errors.Join(c.onlySelect(ctx, call, sql, files), c.ownViews(ctx, call, opened, db, files)); err != nil {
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
	res.Skips, err = c.skips(ctx, call, sql, files)
	return res, err
}
