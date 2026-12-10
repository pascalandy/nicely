package client

import (
	"fmt"
	"slices"
	"strings"
)

type rawResult struct {
	exit         int
	stdout       []byte
	stderr       []byte
	passwordArgs bool
	jsonInputArg string
	pdfInputArg  string
}

func mapExit(mode exitMode, raw rawResult) ([]string, error) {
	probe := mode == modeIsEncrypted || mode == modeRequiresPassword
	stderr := string(raw.stderr)
	switch raw.exit {
	case 0:
		return nil, matchTerminalError(mode, raw, stderr)
	case 2:
		if probe && onlyWarnings(stderr) {
			return nil, nil
		}
		if err := matchTerminalError(mode, raw, stderr); err != nil {
			return nil, err
		}
	case 3:
		if !probe {
			warnings := textLines(stderr)
			if mode == modeCheck {
				warnings = slices.DeleteFunc(warnings, func(line string) bool {
					_, measurement := strings.CutPrefix(line, memoryUsagePrefix)
					return measurement
				})
			}
			if raw.passwordArgs || len(warnings) == 0 {
				// An empty detail signals that qpdf's warnings need a generic message.
				warnings = []string{""}
			}
			return warnings, nil
		}
		if mode == modeRequiresPassword && onlyWarnings(stderr) {
			return nil, nil
		}
	}
	return nil, &RuntimeError{Reason: fmt.Sprintf("qpdf exited with status %d", raw.exit)}
}

func (raw rawResult) errorDetail(line string) string {
	if raw.passwordArgs {
		return "qpdf reported an error"
	}
	return line
}

func textLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
