package client

import (
	"fmt"
	"strings"
)

type rawResult struct {
	exit   int
	stdout []byte
	stderr []byte
}

func mapExit(mode exitMode, raw rawResult) error {
	stdoutLines := textLines(string(raw.stdout))
	stderrLines := textLines(string(raw.stderr))
	switch raw.exit {
	case 0:
		if mode == modeDeviceEndpoints {
			// intake.toml: sources-lavfi exits 0 despite unsupported device listing.
			if err := matchDiagnostics(mode, stdoutLines); err != nil {
				return err
			}
			if err := matchDiagnostics(mode, stderrLines); err != nil {
				return err
			}
		}
		return nil
	case 69:
		// intake.toml: max-error-rate experiment exits 69 on decode errors.
		return &ErrorRateExceededError{Reason: "ffmpeg decode error rate exceeded threshold"}
	}
	if err := matchDiagnostics(mode, stderrLines); err != nil {
		return err
	}
	// Last branch maps every remaining non-zero exit to RUNTIME with exit 1.
	return &RuntimeError{Reason: fmt.Sprintf("ffmpeg exited with status %d", raw.exit)}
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
