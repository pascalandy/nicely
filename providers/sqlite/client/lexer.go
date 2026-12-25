package client

import (
	"fmt"
	"strings"
)

// lexer follows the strings, quoted names and comments of SQL, as the shell of sqlite3 does.
type lexer struct {
	// end closes the part that is open: a quote, a bracket, a line end after --, or a star for a block comment.
	end, last byte
}

// next reads one byte, and reports whether that byte stands outside every string, name and comment.
func (l *lexer) next(b byte) bool {
	last := l.last
	l.last = b
	switch {
	case l.end == '*':
		if last == '*' && b == '/' {
			l.end, l.last = 0, 0
		}
		return false
	case l.end != 0:
		if b == l.end {
			l.end, l.last = 0, 0
		}
		return false
	case last == '-' && b == '-':
		l.end = '\n'
	case last == '/' && b == '*':
		l.end, l.last = '*', 0
	case b == '[':
		l.end = ']'
	case strings.IndexByte("'\"`", b) >= 0:
		l.end = b
	}
	return l.end == 0
}

// oneStatement gives the only statement of a text without its semicolon. Comments and empty statements do not count.
func oneStatement(sql string) (string, error) {
	var l lexer
	var found []string
	start, content := 0, false
	finish := func(end int) {
		if content {
			found = append(found, sql[start:end])
		}
		start, content = end+1, false
	}
	for at := range len(sql) {
		plain := l.next(sql[at])
		switch {
		case plain && sql[at] == ';':
			finish(at)
		case l.end == '\n' || l.end == '*' || !plain && l.end == 0 && l.last == 0 && sql[at] == '/' || sql[at] == '\n':
			// A comment, or its last byte.
		case plain && (strings.HasPrefix(sql[at:], "--") || strings.HasPrefix(sql[at:], "/*")) || strings.IndexByte(" \t\r", sql[at]) >= 0:
			// The first byte of a comment, or white space.
		default:
			content = true
		}
	}
	finish(len(sql))
	if len(found) != 1 || strings.TrimSpace(found[0])[0] == '.' || strings.ContainsRune(sql, 0) {
		return "", invalid("sql", "the text is not one SQL statement")
	}
	return found[0], nil
}

// guard refuses a script with a line that the shell takes for itself: a dot-command, or a # comment.
// A dot-command can turn the protections of the shell off. A NUL character hides the rest of its line from the shell.
type guard struct {
	lexer
	line   int
	inside bool
}

func (g *guard) Write(data []byte) (int, error) {
	for _, b := range data {
		if b == 0 || !g.inside && g.end == 0 && (b == '.' || b == '#') {
			return 0, fail(CodeSQLUnsafe, "sql_unsafe", fmt.Sprintf("line %d: a dot-command, a # line or a NUL character", g.line+1))
		}
		g.next(b)
		if g.inside = b != '\n'; !g.inside {
			g.line++
		}
	}
	return len(data), nil
}
