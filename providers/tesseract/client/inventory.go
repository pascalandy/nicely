package client

import (
	"fmt"
	"strings"
)

// nonEmptyLines splits listing output and drops blank lines.
func nonEmptyLines(stdout []byte) []string {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(stdout)), "\n") {
		if trimmed := strings.TrimRight(line, " \r"); strings.TrimSpace(trimmed) != "" {
			lines = append(lines, trimmed)
		}
	}
	return lines
}

func drift(what string) error {
	return &RuntimeError{Err: fmt.Errorf("unexpected tesseract output: %s", what)}
}

// parseLanguages reads --list-langs: a header, then one language name per line.
func parseLanguages(stdout []byte) (LanguagesResult, error) {
	lines := nonEmptyLines(stdout)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "List of available languages in ") {
		return LanguagesResult{}, drift("--list-langs header")
	}
	langs := make([]string, 0, len(lines)-1)
	for _, line := range lines[1:] {
		if !langNamePattern.MatchString(line) {
			return LanguagesResult{}, drift("--list-langs language name")
		}
		langs = append(langs, line)
	}
	return LanguagesResult{Languages: langs}, nil
}

// parseRows counts the rows after a diagnostic header. A parameter row must carry a tab.
func parseRows(stdout []byte, header string, requireTab bool) (int, error) {
	lines := nonEmptyLines(stdout)
	if len(lines) == 0 || lines[0] != header {
		return 0, drift("diagnostic header " + header)
	}
	for _, line := range lines[1:] {
		if requireTab && !strings.Contains(line, "\t") {
			return 0, drift("diagnostic row without a tab")
		}
	}
	return len(lines) - 1, nil
}
