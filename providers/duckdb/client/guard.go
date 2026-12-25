package client

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// settings holds the names that a statement passes to the CSV reader, for each path.
type settings map[string][]string

// guard checks the SQL that names files, and gives its settings for the CSV reader.
func (c Client) guard(ctx context.Context, call provider.Call, sql, opened, db string, files []string) (settings, error) {
	if len(files) == 0 {
		return nil, nil
	}
	tree, err := c.onlySelect(ctx, call, sql, files)
	if err != nil {
		return nil, err
	}
	csv := settings{}
	csv.collect(tree)
	return csv, c.ownViews(ctx, call, opened, db, files)
}

// collect finds each call such as read_csv('a.csv', skip = 1) or skip := 1 in the tree of a statement.
func (s settings) collect(tree any) {
	switch t := tree.(type) {
	case []any:
		for _, child := range t {
			s.collect(child)
		}
	case map[string]any:
		if name, _ := t["function_name"].(string); strings.Contains(strings.ToLower(name), "csv") {
			s.add(t)
		}
		for _, child := range t {
			s.collect(child)
		}
	}
}

func (s settings) add(function map[string]any) {
	var names, paths []string
	arguments, _ := function["arguments"].([]any)
	for i, one := range arguments {
		argument, _ := one.(map[string]any)
		if name, _ := argument["name"].(string); name != "" {
			names = append(names, strings.ToLower(name))
			continue
		}
		expression, _ := argument["expression"].(map[string]any)
		if left, ok := expression["left"].(map[string]any); ok {
			if columns, _ := left["column_names"].([]any); len(columns) == 1 {
				name, _ := columns[0].(string)
				names = append(names, strings.ToLower(name))
			}
		} else if i == 0 {
			paths = texts(expression)
		}
	}
	for _, path := range paths {
		path = filepath.Clean(path)
		s[path] = append(s[path], names...)
	}
}

// texts gives each text constant of an expression, such as the paths of a list.
func texts(tree any) []string {
	var found []string
	switch t := tree.(type) {
	case []any:
		for _, child := range t {
			found = append(found, texts(child)...)
		}
	case map[string]any:
		if value, ok := t["text"].(string); ok {
			found = append(found, value)
		}
		for _, child := range t {
			found = append(found, texts(child)...)
		}
	}
	return found
}

// onlySelect lets the parser of duckdb prove that a text is one SELECT statement. With a named file, COPY could replace that file.
func (c Client) onlySelect(ctx context.Context, call provider.Call, sql string, files []string) (any, error) {
	var got []struct {
		J struct {
			Error      bool              `json:"error"`
			Type       string            `json:"error_type"`
			Message    string            `json:"error_message"`
			Statements []json.RawMessage `json:"statements"`
		}
	}
	if err := c.objects(ctx, call, Memory, files[0], "SELECT json_serialize_sql("+text(sql)+`) AS "J"`, &got); err != nil {
		return nil, err
	}
	switch {
	case len(got) != 1:
		return nil, errShape
	case got[0].J.Error && got[0].J.Type == "parser":
		return nil, fail(CodeSQLInvalid, "sql_invalid", "Parser Error: "+got[0].J.Message)
	case got[0].J.Error:
		return nil, fail(CodeSQLUnsafe, "sql_select", files[0])
	case len(got[0].J.Statements) != 1:
		return nil, invalid("sql", "the text holds more than one statement")
	}
	var tree any
	if err := json.Unmarshal(got[0].J.Statements[0], &tree); err != nil {
		return nil, errors.Join(errShape, err)
	}
	if !reads(tree) {
		return nil, fail(CodeSQLUnsafe, "sql_select", files[0])
	}
	return tree, nil
}

// hiddenSQL lists the functions that run a text as SQL. The parser does not see the statement in that text.
var hiddenSQL = []string{"query", "json_execute_serialized_sql"}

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
		if name, ok := t["function_name"].(string); ok && slices.Contains(hiddenSQL, strings.ToLower(name)) {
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
	if opened == Memory {
		return nil
	}
	var found []struct{ N int }
	err := c.objects(ctx, call, opened, db, `SELECT count(*) AS "N" FROM (SELECT sql AS s FROM duckdb_views() WHERE NOT internal
		UNION ALL SELECT macro_definition FROM duckdb_functions() WHERE NOT internal) WHERE regexp_matches(lower(s), `+text("(^|[^a-z0-9_])("+strings.Join(hiddenSQL, "|")+`)"? *[(]`)+")", &found)
	if err != nil || len(found) != 1 {
		return errors.Join(errShape, err)
	}
	if found[0].N > 0 {
		return fail(CodeSQLUnsafe, "sql_select", files[0])
	}
	return nil
}
