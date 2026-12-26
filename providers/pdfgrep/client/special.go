package client

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
)

// special finds a pipe, a socket, or a device that pdfgrep would open in a folder. A pipe would block the search, and
// opening it can stop the program that writes to it. pdfgrep follows no link inside the folder.
func (r Request) special(root string) (string, error) {
	globs := r.Include
	if len(globs) == 0 {
		globs = []string{"*.[pP][dD][fF]"}
	}
	found := ""
	// The slash makes WalkDir follow a root that is a link, as pdfgrep does.
	err := filepath.WalkDir(root+"/", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Type().IsRegular() || entry.Type() == fs.ModeSymlink {
			return nil
		}
		opened := false
		for _, glob := range globs {
			fits, sure := match(glob, entry.Name())
			opened = opened || fits || !sure
		}
		for _, glob := range r.Exclude {
			fits, sure := match(glob, entry.Name())
			opened = opened && (!fits || !sure)
		}
		if !opened {
			return nil
		}
		found = path
		return filepath.SkipAll
	})
	return found, err
}

// match reads a glob as fnmatch does with FNM_PERIOD in a UTF-8 locale. It is not sure about the rare forms.
func match(glob, name string) (fits, sure bool) {
	if strings.HasPrefix(name, ".") && !strings.HasPrefix(strings.TrimPrefix(glob, `\`), ".") {
		return false, true
	}
	var expr strings.Builder
	for i := 0; i < len(glob); i++ {
		switch glob[i] {
		case '*':
			expr.WriteString(".*")
		case '?':
			expr.WriteString(".")
		case '[':
			set, length := bracket(glob[i:])
			if length == 0 {
				return false, false
			}
			expr.WriteString(set)
			i += length - 1
		case '\\':
			i++
			if i == len(glob) {
				return false, false
			}
			fallthrough
		default:
			expr.WriteString(literal(glob[i]))
		}
	}
	compiled, err := regexp.Compile("(?s)^(?:" + expr.String() + ")$")
	if err != nil {
		return false, false
	}
	return compiled.MatchString(name), true
}

func literal(char byte) string { return regexp.QuoteMeta(string([]byte{char})) }

// classes gives the letters of each class beyond ASCII too.
var classes = map[string]string{
	"[:alpha:]": `\pL`, "[:digit:]": `0-9`, "[:alnum:]": `\pL0-9`, "[:upper:]": `\p{Lu}`, "[:lower:]": `\p{Ll}`,
	"[:xdigit:]": `0-9A-Fa-f`,
}

// bracket gives the set at the start of a glob, and its length. The length is 0 for a form that it does not read.
func bracket(glob string) (string, int) {
	set, i := "[", 1
	if i < len(glob) && (glob[i] == '!' || glob[i] == '^') {
		set, i = "[^", 2
	}
	for first := i; i < len(glob); i++ {
		switch {
		case glob[i] == ']' && i > first:
			return set + "]", i + 1
		case glob[i] == '[' && i+1 < len(glob) && strings.IndexByte(":.=", glob[i+1]) >= 0:
			name, _, closed := strings.Cut(glob[i:], ":]")
			class, known := classes[name+":]"]
			if !closed || !known {
				return "", 0
			}
			set += class
			i += len(name) + 1
		case glob[i] == '\\':
			i++
			if i == len(glob) {
				return "", 0
			}
			set += literal(glob[i])
		case glob[i] == '-':
			set += "-"
		default:
			set += literal(glob[i])
		}
	}
	return "", 0
}
