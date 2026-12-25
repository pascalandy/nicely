package client

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Schema is the SQL text of the schema.
type Schema struct {
	SQL   string `json:"sql"`
	Bytes int    `json:"bytes"`
}

// Table is one table or view.
type Table struct {
	Schema  string `json:"schema"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Columns int    `json:"columns"`
}

// Tables lists the tables and views.
type Tables struct {
	Tables []Table `json:"tables"`
	Count  int     `json:"count"`
}

// Index is one index.
type Index struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Table  string `json:"table"`
	Unique bool   `json:"unique"`
	SQL    string `json:"sql"`
}

// Indexes lists the indexes.
type Indexes struct {
	Indexes []Index `json:"indexes"`
	Count   int     `json:"count"`
}

// Function is one overload of a SQL function.
type Function struct {
	Signature   string   `json:"signature"`
	Type        string   `json:"type"`
	Description string   `json:"description"`
	Examples    []string `json:"examples"`
}

// Manual holds the overloads of one SQL function.
type Manual struct {
	Functions []Function `json:"functions"`
	Count     int        `json:"count"`
}

// objects reads rows of a statement of this package into a slice.
func (c Client) objects(ctx context.Context, call provider.Call, file, input, sql string, into any) error {
	out, err := c.run(ctx, call, session{db: file, input: input, setup: []string{sql}})
	if err != nil {
		return ownFailure(err)
	}
	if err := json.Unmarshal([]byte(out), into); err != nil {
		return errors.Join(errShape, err)
	}
	return nil
}

func pattern(like string) string {
	if like == "" {
		return "'%'"
	}
	return text(like)
}

// Schema gives the CREATE statements as duckdb keeps them. The indented form needs an extension.
func (c Client) Schema(ctx context.Context, call provider.Call, db, like string) (Schema, error) {
	if err := checkDatabase(db); err != nil {
		return Schema{}, err
	}
	if strings.HasPrefix(like, "-") {
		return Schema{}, invalid("name", "a pattern cannot start with a hyphen")
	}
	line := ".schema --no-indent"
	if like != "" {
		line = dot(line, like)
	}
	out, err := c.run(ctx, call, session{db: local(db), input: db, setup: []string{line}})
	if err != nil {
		return Schema{}, ownFailure(err)
	}
	if out == "" && like != "" {
		return Schema{}, fail(CodeNotFound, "not_found", like)
	}
	return Schema{out, len(out)}, nil
}

// Tables lists what .tables shows, with the number of columns. The shell draws that list as boxes only.
func (c Client) Tables(ctx context.Context, call provider.Call, db string) (Tables, error) {
	res := Tables{Tables: []Table{}}
	if err := checkDatabase(db); err != nil {
		return res, err
	}
	err := c.objects(ctx, call, local(db), db, `SELECT schema_name AS "schema", table_name AS "name", 'table' AS "type", column_count AS "columns"
		FROM duckdb_tables() WHERE NOT internal
		UNION ALL SELECT schema_name, view_name, 'view', column_count FROM duckdb_views() WHERE NOT internal ORDER BY ALL`, &res.Tables)
	res.Count = len(res.Tables)
	return res, err
}

// Indexes lists what .indexes shows, with the table and the SQL of each index.
func (c Client) Indexes(ctx context.Context, call provider.Call, db, like string) (Indexes, error) {
	res := Indexes{Indexes: []Index{}}
	if err := checkDatabase(db); err != nil {
		return res, err
	}
	err := c.objects(ctx, call, local(db), db, `SELECT schema_name AS "schema", index_name AS "name", table_name AS "table", is_unique AS "unique", sql
		FROM duckdb_indexes() WHERE table_name LIKE `+pattern(like)+` ORDER BY ALL`, &res.Indexes)
	res.Count = len(res.Indexes)
	return res, err
}

// Manual gives what .manual shows for one function. That command exits 0 for an unknown name.
func (c Client) Manual(ctx context.Context, call provider.Call, name string) (Manual, error) {
	if name == "" || strings.ContainsRune(name, 0) {
		return Manual{}, invalid("name", "bad function name")
	}
	var rows []struct {
		Name, Kind, Varargs, Returns, Description string
		Parameters                                []string
		Types                                     []string
		Examples                                  []string
	}
	err := c.objects(ctx, call, Memory, name, `SELECT function_name AS "Name", function_type AS "Kind", varargs AS "Varargs", return_type AS "Returns",
		description AS "Description", parameters AS "Parameters", parameter_types AS "Types", examples AS "Examples"
		FROM duckdb_functions() WHERE function_name = lower(`+text(name)+`) ORDER BY ALL`, &rows)
	if err != nil {
		return Manual{}, err
	}
	if len(rows) == 0 {
		return Manual{}, fail(CodeNotFound, "no_function", name)
	}
	res := Manual{Functions: []Function{}, Count: len(rows)}
	for _, row := range rows {
		var params []string
		for i, p := range row.Parameters {
			if i < len(row.Types) && row.Types[i] != "" {
				p += " " + row.Types[i]
			}
			params = append(params, p)
		}
		if row.Varargs != "" {
			params = append(params, "... "+row.Varargs)
		}
		f := Function{row.Name + "(" + strings.Join(params, ", ") + ")", row.Kind, row.Description, append([]string{}, row.Examples...)}
		if row.Returns != "" {
			f.Signature += " -> " + row.Returns
		}
		res.Functions = append(res.Functions, f)
	}
	return res, nil
}
