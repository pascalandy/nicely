package client

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// rowTable holds the rows of the caller once, so the rows that the client checks are the rows that it gives.
const rowTable = `"ncly-rows"`

// selects reports whether a statement can fill a table. The others, such as PRAGMA, give names and settings only.
func selects(statement string) bool {
	var l lexer
	word := strings.Builder{}
	for at := range len(statement) {
		plain := l.next(statement[at])
		if plain && unicode.IsLetter(rune(statement[at])) {
			word.WriteByte(statement[at])
		} else if word.Len() > 0 {
			break
		}
	}
	return slices.Contains([]string{"SELECT", "WITH", "VALUES"}, strings.ToUpper(word.String()))
}

// store fills rowTable with the rows of a statement. Own names avoid those that differ only in case or that an inner query changes.
// The plus takes the type of a column away, so no value is converted.
func store(kind, statement string, columns int) string {
	names, values := make([]string, columns), make([]string, columns)
	for i := range columns {
		names[i] = fmt.Sprintf("c%d", i)
		values[i] = fmt.Sprintf("+c%d AS c%d", i, i)
	}
	return "CREATE " + kind + " " + rowTable + " AS WITH q(" + strings.Join(names, ", ") + ") AS (\n" + statement + "\n) SELECT " + strings.Join(values, ", ") + " FROM q"
}

// stored reads rowTable under the names that the caller chose.
func stored(columns []string) string {
	values := make([]string, len(columns))
	for i, name := range columns {
		values[i] = fmt.Sprintf(`c%d AS "%s"`, i, strings.ReplaceAll(name, `"`, `""`))
	}
	return "SELECT " + strings.Join(values, ", ") + " FROM " + rowTable + " ORDER BY rowid"
}

// cutRows counts the rows with a NUL character in a text, because sqlite3 leaves out the rest of that text in every format.
func cutRows(columns int) string {
	tests := make([]string, columns)
	for i := range columns {
		tests[i] = fmt.Sprintf("typeof(c%d) = 'text' AND instr(CAST(c%d AS BLOB), x'00') > 0", i, i)
	}
	return "SELECT count(*) AS n FROM " + rowTable + " WHERE " + strings.Join(tests, " OR ")
}

func cutText() error {
	return invalid("nul", "a text of the result holds a NUL character, and sqlite3 cuts it there")
}
