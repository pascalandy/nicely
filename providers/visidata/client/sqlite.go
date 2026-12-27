package client

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

func sqliteProgram(manifest []byte) wrap.Program {
	p := program(manifest)
	p.Name = "sqlite3"
	return p
}

// Inspect a private copy before VisiData opens a subsheet. json_array
// rejects BLOBs even when a column contains a mixture of storage classes.
func sqliteRows(ctx context.Context, call provider.Call, manifest []byte, path string) ([][]string, error) {
	query := func(sql string, dest any) error {
		p := sqliteProgram(manifest)
		p.Args = []string{"-safe", "-readonly", "-init", "/dev/null", "-json", path, sql}
		end, problem := wrap.Exec(ctx, call, p)
		if problem != nil {
			return &Failure{*problem}
		}
		if end.Exit != 0 || len(end.Stderr) != 0 || json.Unmarshal(end.Stdout, dest) != nil {
			return ErrInvalid
		}
		return nil
	}
	var tables []struct{ Name, Type, SQL string }
	if err := query("SELECT name,type,sql FROM sqlite_schema WHERE type IN ('table','view')", &tables); err != nil {
		return nil, err
	}
	if len(tables) != 1 || tables[0].Type != "table" || !strings.HasPrefix(strings.ToUpper(tables[0].SQL), "CREATE TABLE ") {
		return nil, ErrInvalid
	}
	name := tables[0].Name
	var columns []struct {
		Name   string
		Hidden int
	}
	if err := query("SELECT name,hidden FROM pragma_table_xinfo('"+strings.ReplaceAll(name, "'", "''")+"') ORDER BY cid", &columns); err != nil {
		return nil, err
	}
	quote := func(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
	var headers, quoted []string
	for _, col := range columns {
		if col.Hidden != 0 {
			return nil, ErrInvalid
		}
		headers = append(headers, col.Name)
		quoted = append(quoted, quote(col.Name))
	}
	var records []struct{ Cells string }
	if err := query("SELECT json_array("+strings.Join(quoted, ",")+") AS cells FROM "+quote(name), &records); err != nil {
		return nil, err
	}
	rows := [][]string{headers}
	for _, record := range records {
		values, err := arrays([]byte(record.Cells))
		if err != nil || len(values) != 1 {
			return nil, ErrInvalid
		}
		rows = append(rows, values[0])
	}
	return rows, nil
}
