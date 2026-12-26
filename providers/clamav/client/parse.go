package client

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

const summary = "----------- SCAN SUMMARY -----------"

// parse reads one verdict per link. A file without a verdict fails, because clamscan exits 0 or 1
// although it did not read every file.
func parse(text, prefix string, files []File, exit int) (Report, error) {
	lines, totals, ok := strings.Cut(text, summary)
	if !ok {
		return Report{}, fmt.Errorf("exit %d without a summary", exit)
	}
	report := Report{Files: slices.Clone(files)}
	_, count, _ := strings.Cut(totals, "Known viruses: ")
	count, _, _ = strings.Cut(count, "\n")
	signatures, err := strconv.Atoi(count)
	if err != nil {
		return Report{}, fmt.Errorf("no count of signatures in the summary")
	}
	report.Signatures = signatures
	seen := make([]string, len(files))
	missed := make([]contract.Code, len(files))
	found := false
	for line := range strings.Lines(lines) {
		rest, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), prefix)
		number, verdict, split := strings.Cut(rest, ": ")
		i, err := strconv.Atoi(number)
		if !ok || !split || err != nil || i < 0 || i >= len(files) {
			continue
		}
		name, match := strings.CutSuffix(verdict, " FOUND")
		code, partial := unread(name)
		switch {
		case match && partial:
			missed[i], found = code, true
		case match:
			found = true
			// clamscan can report one signature twice for the raw and the normalized text.
			if !slices.Contains(report.Files[i].Matches, name) {
				report.Files[i].Matches = append(report.Files[i].Matches, name)
			}
		case seen[i] == "":
			seen[i] = verdict
		}
	}
	failed := false
	for i := range report.Files {
		file := &report.Files[i]
		if file.Err != nil || len(file.Matches) > 0 {
			continue
		}
		switch verdict := seen[i]; {
		case missed[i] != "":
			file.Err = &PathError{Code: missed[i], Path: file.Path}
		case verdict == "OK", verdict == "Empty file":
			continue
		case verdict == "Access denied":
			file.Err = &PathError{Code: CodePermissionDenied, Path: file.Path}
		default:
			file.Err = &RuntimeError{Err: fmt.Errorf("no verdict: %q", seen[i])}
		}
		failed = true
	}
	if exit == 0 && !found || exit == 1 && found || exit == 2 && failed {
		return report, nil
	}
	return Report{}, fmt.Errorf("exit %d does not match the verdicts", exit)
}
