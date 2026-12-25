package client

import (
	"fmt"
	"regexp"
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

// tclVariable matches a variable of SQLite such as $name(any text), whose parentheses can hold a quote or a semicolon.
var tclVariable = regexp.MustCompile(`^[$@#:][\w$:\x80-\xff]*\(`)

// oneStatement gives the only statement of a text without its semicolon and the comments before it. Empty statements do not count.
func oneStatement(sql string) (string, error) {
	refused := invalid("sql", "the text is not one SQL statement")
	sql = strings.TrimPrefix(sql, "\ufeff")
	if strings.ContainsRune(sql, 0) {
		return "", refused
	}
	var l lexer
	var found []string
	start := -1
	for at := 0; at <= len(sql); at++ {
		if at == len(sql) || l.end == 0 && sql[at] == ';' {
			if start >= 0 {
				found = append(found, sql[start:at])
			}
			start, l = -1, lexer{}
			continue
		}
		outside := l.end == 0
		if outside && tclVariable.MatchString(sql[at:min(len(sql), at+200)]) {
			return "", refused
		}
		// Both bytes that open a comment belong to it.
		pair := sql[max(0, at-1):min(len(sql), at+2)]
		comment := l.end == '\n' || l.end == '*' || strings.Contains(pair, "--") || strings.Contains(pair, "/*")
		if start < 0 && !comment && strings.IndexByte(" \t\r\n\f", sql[at]) < 0 {
			start = at
		}
		l.next(sql[at])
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
