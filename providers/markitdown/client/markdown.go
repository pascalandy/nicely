package client

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

const zipTitle = "Content from the zip file `"

// shapes hold the first text that each converter writes. Another start means that a fallback ran after a failure.
var shapes = map[Format]string{
	FormatCSV: "|", FormatXLS: "## ", FormatXLSX: "## ", FormatMSG: "# Email Message", FormatZIP: zipTitle, FormatPPTX: "<!-- Slide number: ",
}

// verify reads the whole Markdown before its publication.
func (j *job) verify(r io.Reader, res *Result) error {
	text, err := io.ReadAll(r)
	if err != nil {
		return &RuntimeError{Err: err}
	}
	if len(bytes.TrimSpace(text)) == 0 {
		return &SubjectError{Code: CodeEmptyOutput, Subject: j.Input}
	}
	drift := func(what string) error { return &RuntimeError{Err: fmt.Errorf("unexpected Markdown: %s", what)} }
	if !utf8.Valid(text) {
		return drift("not UTF-8")
	}
	format := j.doc.format
	fallback := format != FormatZIP && format != FormatText && bytes.HasPrefix(text, []byte(zipTitle))
	if fallback || !bytes.HasPrefix(bytes.TrimSpace(text), []byte(shapes[format])) {
		if format == FormatCSV {
			// The CSV reader failed, such as on a cell over 131072 characters, and the raw text came out.
			return &SubjectError{Code: CodeInvalidInput, Subject: j.Input}
		}
		return drift("shape of " + string(format))
	}
	res.Lines = bytes.Count(text, []byte("\n"))
	if !bytes.HasSuffix(text, []byte("\n")) {
		res.Lines++
	}
	if format == FormatXLSX || format == FormatXLS || format == FormatZIP {
		res.Rounded = rounded(string(text))
	}
	if format == FormatZIP {
		res.Skipped = skipped(string(text), j.doc.names)
		if res.Files = len(j.doc.names) - len(res.Skipped); res.Files == 0 {
			return &SubjectError{Code: CodeEmptyOutput, Subject: j.Input}
		}
	}
	return nil
}

// roundForm finds the two forms that markitdown gives to a number of a workbook with more digits than it writes.
// See sources/markitdown-more.txt.
var roundForm = regexp.MustCompile(`^-?(?:[0-9]\.[0-9]{6}e[+-][0-9]{2,3}|[0-9]+\.[0-9]{5}[1-9])$`)

func rounded(text string) (count int) {
	for line := range strings.SplitSeq(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		for cell := range strings.SplitSeq(line, "|") {
			if roundForm.MatchString(strings.TrimSpace(cell)) {
				count++
			}
		}
	}
	return count
}

// skipped returns the files of a ZIP without a heading in the Markdown.
func skipped(text string, names []string) []string {
	headings := map[string]int{}
	for line := range strings.SplitSeq(text, "\n") {
		if name, ok := strings.CutPrefix(line, "## File: "); ok {
			headings[name]++
		}
	}
	missing := []string{}
	for _, name := range names {
		plain := strings.TrimRight(name, " \t")
		if headings[plain] == 0 {
			missing = append(missing, name)
			continue
		}
		headings[plain]--
	}
	return missing
}
