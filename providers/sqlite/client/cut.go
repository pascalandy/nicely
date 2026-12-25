package client

import (
	"context"
	"errors"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
)

// textColumns collects the columns that hold a text in at least one row.
type textColumns map[string]bool

func (t textColumns) add(_ []string, row map[string]any) {
	for name, value := range row {
		if _, ok := value.(string); ok {
			t[name] = true
		}
	}
}

// checkCut refuses a result with a NUL character in a text, because sqlite3 leaves out the rest of that text in every format.
// A statement such as PRAGMA, which cannot stand inside another one, stays unchecked. Such a result holds names and settings only.
func (c Client) checkCut(ctx context.Context, call provider.Call, file, input, sql string, params []Param, columns textColumns) error {
	if len(columns) == 0 {
		return nil
	}
	var tests []string
	for name := range columns {
		quoted := `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
		tests = append(tests, "typeof("+quoted+") = 'text' AND instr(CAST("+quoted+" AS BLOB), x'00') > 0")
	}
	around := "SELECT count(*) AS n FROM (\n" + firstStatement(sql) + "\n) WHERE " + strings.Join(tests, " OR ")
	out, err := c.run(ctx, call, session{db: file, input: input, json: true, steps: bound(around, params)})
	var refused *CodeError
	if errors.As(err, &refused) && refused.Code == CodeSQLInvalid {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != `[{"n":0}]` {
		return invalid("nul", "a text of the result holds a NUL character, and sqlite3 cuts it there")
	}
	return nil
}

// firstStatement gives the text before the first semicolon outside a string, a quoted name, or a comment.
// A comment after that semicolon would hide the end of the statement around it.
func firstStatement(sql string) string {
	ends := map[string]string{"'": "'", `"`: `"`, "`": "`", "[": "]", "--": "\n", "/*": "*/"}
	for at := 0; at < len(sql); at++ {
		if sql[at] == ';' {
			return sql[:at]
		}
		for start, end := range ends {
			if !strings.HasPrefix(sql[at:], start) {
				continue
			}
			// A doubled quote inside a string ends it and starts the next one, which gives the same place.
			skip := strings.Index(sql[at+len(start):], end)
			if skip < 0 {
				return sql
			}
			at += len(start) + skip + len(end) - 1
			break
		}
	}
	return sql
}
