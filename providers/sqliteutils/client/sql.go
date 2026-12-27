package client

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func validName(name string) bool {
	return name != "" && utf8.ValidString(name) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// Only top-level words identify the main verb of a WITH statement.
// Skip quoted values, comments and parenthesized subqueries. SQLite
// validates the syntax after this single-statement boundary check.
func tokens(sql string) []string { return wordsAt(sql, 0, true) }

func wordsAt(sql string, level int, validate bool) []string {
	if strings.ContainsRune(sql, 0) {
		return nil
	}
	var words []string
	depth := 0
	done := false
	for len(sql) > 0 {
		c := sql[0]
		switch {
		case strings.ContainsRune(" \r\n\t\f", rune(c)):
			sql = sql[1:]
			continue
		case strings.HasPrefix(sql, "--"):
			_, sql, _ = strings.Cut(sql, "\n")
			continue
		case strings.HasPrefix(sql, "/*"):
			var ok bool
			_, sql, ok = strings.Cut(sql[2:], "*/")
			if !ok {
				return nil
			}
			continue
		}
		if done {
			return nil
		}
		switch c {
		case ';':
			if depth != 0 {
				return nil
			}
			done = true
			sql = sql[1:]
		case '(':
			depth++
			sql = sql[1:]
		case ')':
			depth--
			if depth < 0 {
				return nil
			}
			sql = sql[1:]
		case '\'', '"', '`', '[':
			end := c
			if end == '[' {
				end = ']'
			}
			i := 1
			for ; i < len(sql); i++ {
				if sql[i] != end {
					continue
				}
				if end != ']' && i+1 < len(sql) && sql[i+1] == end {
					i++
					continue
				}
				break
			}
			if i == len(sql) {
				return nil
			}
			if depth == level {
				words = append(words, sql[:i+1])
			}
			sql = sql[i+1:]
		default:
			i := 1
			separator := level == 1 && (c == '=' || c == ',')
			for !separator && i < len(sql) && !strings.ContainsRune(" \r\n\t\f(),;-'\"[`/*=+", rune(sql[i])) {
				i++
			}
			word := sql[:i]
			sql = sql[i:]
			if validate && strings.EqualFold(word, "load_extension") {
				return nil
			}
			if depth == level {
				words = append(words, word)
			}
		}
	}
	if depth != 0 || len(words) == 0 {
		return nil
	}
	if validate && strings.EqualFold(words[0], "with") {
		for i, w := range words[1:] {
			switch strings.ToUpper(w) {
			case "SELECT", "VALUES", "INSERT", "UPDATE", "DELETE", "REPLACE":
				return words[i+1:]
			}
		}
		return nil
	}
	return words
}

func validSQL(sql string, write bool) bool {
	words := tokens(sql)
	if len(words) == 0 {
		return false
	}
	switch strings.ToUpper(words[0]) {
	case "SELECT", "VALUES":
		return !write
	case "INSERT", "UPDATE", "DELETE", "REPLACE":
		return write
	}
	return false
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }
