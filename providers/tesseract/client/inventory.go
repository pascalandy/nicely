package client

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var langHeaderCountPattern = regexp.MustCompile(`\((\d+)\):$`)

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

// parseLanguages reads --list-langs and verifies that the row count matches the header count.
func parseLanguages(stdout []byte) (LanguagesResult, error) {
	lines := nonEmptyLines(stdout)
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "List of available languages in ") {
		return LanguagesResult{}, drift("--list-langs header")
	}
	m := langHeaderCountPattern.FindStringSubmatch(lines[0])
	if len(m) != 2 {
		return LanguagesResult{}, drift("--list-langs count")
	}
	declared, err := strconv.Atoi(m[1])
	if err != nil || declared < 1 {
		return LanguagesResult{}, drift("--list-langs declared count")
	}
	langs := make([]string, 0, len(lines)-1)
	for _, line := range lines[1:] {
		if !langNamePattern.MatchString(line) {
			return LanguagesResult{}, drift("--list-langs language name")
		}
		langs = append(langs, line)
	}
	if len(langs) != declared {
		return LanguagesResult{}, drift("--list-langs row count mismatch")
	}
	return LanguagesResult{Languages: langs}, nil
}

// parseRows counts the rows after a diagnostic header and enforces minimum rows and tab layout.
func parseRows(stdout []byte, header string, requireTab bool, minRows int) (int, error) {
	lines := nonEmptyLines(stdout)
	if len(lines) == 0 || lines[0] != header {
		return 0, drift("diagnostic header " + header)
	}
	rows := len(lines) - 1
	if rows < minRows {
		return 0, drift("incomplete diagnostic rows")
	}
	for _, line := range lines[1:] {
		if requireTab && !strings.Contains(line, "\t") {
			return 0, drift("diagnostic row without a tab")
		}
	}
	return rows, nil
}
