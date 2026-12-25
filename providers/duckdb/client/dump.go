package client

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Dumped describes the SQL script of a database.
type Dumped struct {
	Written
	Tables int `json:"tables"`
	Rows   int `json:"rows"`
}

// content holds what a dump must keep: each object, and the count and the hash of the rows of each table.
type content struct {
	Kind, S, T, SQL, Note string
	N                     int
}

// Dump writes a database as a SQL script. duckdb can write a script that it cannot load, so the client loads each one again.
func (c Client) Dump(ctx context.Context, call provider.Call, db, like string, t Target) (Dumped, error) {
	res := Dumped{}
	if err := checkDatabase(db); err != nil {
		return res, err
	}
	if strings.HasPrefix(like, "-") {
		return res, invalid("name", "a pattern cannot start with a hyphen")
	}
	var err error
	res.Written, err = c.publish(t, []string{db}, func(dir, file string) error {
		want, err := c.content(ctx, call, local(db), db, like)
		if err != nil {
			return err
		}
		if len(want) == 0 && like != "" {
			return fail(CodeNotFound, "not_found", like)
		}
		line := ".dump"
		if like != "" {
			line = dot(line, like)
		}
		if _, err := c.run(ctx, call, session{db: local(db), input: db, stage: file, setup: []string{line}}); err != nil {
			return ownFailure(err)
		}
		again := filepath.Join(dir, filepath.Base(db))
		if err := c.rebuild(ctx, call, Script{File: file}, again, db); err != nil {
			var refused *CodeError
			if errors.As(err, &refused) {
				return fail(CodeDumpIncomplete, "dump_incomplete", db)
			}
			return err
		}
		got, err := c.content(ctx, call, again, db, like)
		if err != nil {
			return err
		}
		if len(got) != len(want) {
			return fail(CodeDumpIncomplete, "dump_incomplete", db)
		}
		for i, item := range want {
			if got[i] != item {
				return fail(CodeDumpIncomplete, "dump_incomplete", db)
			}
			if item.Kind == "rows" {
				res.Tables++
				res.Rows += item.N
			}
		}
		return nil
	})
	return res, err
}

// content reads the objects, then the rows. With a pattern, .dump leaves out indexes and all that belongs to no table.
func (c Client) content(ctx context.Context, call provider.Call, file, input, like string) ([]content, error) {
	sql := `SELECT 'table' AS "Kind", schema_name AS "S", table_name AS "T", sql AS "SQL", comment AS "Note" FROM duckdb_tables() WHERE NOT internal AND table_name LIKE ` + pattern(like) + `
		UNION ALL SELECT 'view', schema_name, view_name, sql, comment FROM duckdb_views() WHERE NOT internal AND view_name LIKE ` + pattern(like)
	if like == "" {
		sql += `
		UNION ALL SELECT 'schema', schema_name, '', NULL, comment FROM duckdb_schemas() WHERE NOT internal
		UNION ALL SELECT 'column', schema_name, table_name, column_name, comment FROM duckdb_columns() WHERE NOT internal AND comment IS NOT NULL
		UNION ALL SELECT 'index', schema_name, index_name, sql, comment FROM duckdb_indexes()
		UNION ALL SELECT 'sequence', schema_name, sequence_name, sql, comment FROM duckdb_sequences()
		UNION ALL SELECT 'type', schema_name, type_name, NULL, comment FROM duckdb_types() WHERE NOT internal
		UNION ALL SELECT 'function', schema_name, function_name, macro_definition, comment FROM duckdb_functions() WHERE NOT internal`
	}
	var all, rows []content
	if err := c.objects(ctx, call, file, input, sql+" ORDER BY ALL", &all); err != nil {
		return nil, err
	}
	var sums []string
	for _, item := range all {
		if item.Kind == "table" {
			sums = append(sums, `SELECT 'rows' AS "Kind", `+text(item.S)+` AS "S", `+text(item.T)+` AS "T", coalesce(sum(hash("ncly row")), 0)::VARCHAR AS "SQL", count(*) AS "N"
				FROM `+named(item.S)+"."+named(item.T)+` AS "ncly row"`)
		}
	}
	if len(sums) == 0 {
		return all, nil
	}
	err := c.objects(ctx, call, file, input, strings.Join(sums, " UNION ALL ")+" ORDER BY ALL", &rows)
	return append(all, rows...), err
}
