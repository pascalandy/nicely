package client

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
)

// cutMark is the JSON path that makes sqlite3 fail on purpose, and cutMessage is its answer.
const (
	cutMark    = "ncly: NUL in a text"
	cutMessage = "bad JSON path: '" + cutMark + "'"
)

// checked reads the rows of a statement once, under the names of the caller. It fails on a text with a NUL character,
// because sqlite3 leaves out the rest of that text in every format. The check sees the same value that sqlite3 writes.
// It makes no table, so a query about the schema gives its own rows only. The random name hides nothing of the caller.
func checked(statement string, columns []string) string {
	from := "ncly-" + rand.Text()
	names, values := make([]string, len(columns)), make([]string, len(columns))
	for i, name := range columns {
		c := fmt.Sprintf("c%d", i)
		names[i] = c
		// The empty part of the value keeps SQLite from running the failure before it reads a row.
		values[i] = fmt.Sprintf(`CASE WHEN typeof(%s) = 'text' AND instr(%s, char(0)) > 0 THEN json_extract('{}', '%s' || substr(%s, 1, 0)) ELSE %s END AS "%s"`,
			c, c, cutMark, c, c, strings.ReplaceAll(name, `"`, `""`))
	}
	return fmt.Sprintf("WITH \"%s\"(%s) AS MATERIALIZED (\n%s\n) SELECT %s FROM \"%s\"",
		from, strings.Join(names, ", "), statement, strings.Join(values, ", "), from)
}

// setting matches a PRAGMA, whose rows hold names and settings only. No other statement can read it.
var setting = regexp.MustCompile(`^(?i:PRAGMA)\b`)
