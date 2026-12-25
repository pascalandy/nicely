package client

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// rowTable holds the rows of the caller once, so the rows that the client checks are the rows that it gives.
type rowTable struct {
	name    string
	columns int
}

// newRowTable takes a name that no table or view of the caller has.
func newRowTable(columns int) rowTable { return rowTable{"ncly-rows-" + rand.Text(), columns} }

// store fills the table with the rows of a statement. SQLite refuses every text here that is not one SELECT, WITH or VALUES.
// Own names avoid those that differ only in case or that an inner query changes.
// The plus takes the type of a column away, so no value is converted.
func (t rowTable) store(kind, statement string) string {
	names, values := make([]string, t.columns), make([]string, t.columns)
	for i := range t.columns {
		names[i] = fmt.Sprintf("c%d", i)
		values[i] = fmt.Sprintf("+c%d AS c%d", i, i)
	}
	return fmt.Sprintf("CREATE %s \"%s\" AS WITH \"%s-q\"(%s) AS (\n%s\n) SELECT %s FROM \"%s-q\"",
		kind, t.name, t.name, strings.Join(names, ", "), statement, strings.Join(values, ", "), t.name)
}

// stored reads the table under the names that the caller chose.
func (t rowTable) stored(columns []string) string {
	values := make([]string, len(columns))
	for i, name := range columns {
		values[i] = fmt.Sprintf(`c%d AS "%s"`, i, strings.ReplaceAll(name, `"`, `""`))
	}
	return fmt.Sprintf(`SELECT %s FROM "%s" ORDER BY rowid`, strings.Join(values, ", "), t.name)
}

// cut counts the rows with a NUL character in a text, because sqlite3 leaves out the rest of that text in every format.
func (t rowTable) cut() string {
	tests := make([]string, t.columns)
	for i := range t.columns {
		tests[i] = fmt.Sprintf("typeof(c%d) = 'text' AND instr(CAST(c%d AS BLOB), x'00') > 0", i, i)
	}
	return fmt.Sprintf(`SELECT count(*) AS n FROM "%s" WHERE %s`, t.name, strings.Join(tests, " OR "))
}

// setting reports a PRAGMA, whose rows hold names and settings only. No table can take them.
// Any other statement must go through the table, so a text that this client reads wrong is refused and never given.
func setting(statement string) bool {
	return len(statement) > 6 && strings.EqualFold(statement[:6], "PRAGMA") && !strings.Contains(statement, ";")
}

func cutText() error {
	return invalid("nul", "a text of the result holds a NUL character, and sqlite3 cuts it there")
}
