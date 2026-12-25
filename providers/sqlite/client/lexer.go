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

const (
	bom   = "\ufeff"
	space = " \t\r\n\f"
)

// inName reports a byte that a name of SQLite can hold. A $ after it belongs to the name, but @, # and : start a variable.
func inName(b byte) bool {
	return b >= 0x80 || b == '_' || b == '$' || '0' <= b && b <= '9' || 'a' <= b|0x20 && b|0x20 <= 'z'
}

// oneStatement gives the only statement of a text without its semicolon and the comments before it. Empty statements do not count.
// It refuses a variable such as $name(any text), whose parentheses can hold a quote or a semicolon.
func oneStatement(sql string) (string, error) {
	refused := invalid("sql", "the text is not one SQL statement")
	if strings.ContainsRune(sql, 0) {
		return "", refused
	}
	var l lexer
	var found []string
	start, name, variable := -1, false, false
	for at := 0; at <= len(sql); at++ {
		if at == len(sql) || l.end == 0 && sql[at] == ';' {
			if start >= 0 {
				found = append(found, sql[start:at])
			}
			start, name, variable, l = -1, false, false, lexer{}
			continue
		}
		b, outside := sql[at], l.end == 0
		// SQLite reads a byte order mark between two words as a space.
		if outside && !name && strings.HasPrefix(sql[at:], bom) {
			at += len(bom) - 1
			l.last = ' '
			continue
		}
		if outside && variable && b == '(' {
			return "", refused
		}
		variable = outside && (variable && (inName(b) || b == ':') || b == '$' && !name || strings.IndexByte("@#:", b) >= 0)
		name = outside && inName(b)
		// Both bytes that open a comment belong to it.
		pair := sql[max(0, at-1):min(len(sql), at+2)]
		comment := l.end == '\n' || l.end == '*' || strings.Contains(pair, "--") || strings.Contains(pair, "/*")
		if start < 0 && !comment && strings.IndexByte(space, b) < 0 {
			start = at
		}
		l.next(b)
	}
	if len(found) != 1 || found[0][0] == '.' {
		return "", refused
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
