package client

import (
	"errors"
	"strings"
)

var (
	ErrInput  = errors.New("invalid report input")
	ErrOutput = errors.New("invalid report destination")
	errReport = errors.New("incomplete rmlint report")
)

// stderrPatterns maps the messages of a failed run. Evidence: the malformed --replay experiment of intake.toml.
var stderrPatterns = []struct {
	mode, text string
	err        error
}{
	{"replay", "No valid .json files given", ErrInput},
}

func mapStderr(mode, stderr string) error {
	for _, p := range stderrPatterns {
		if p.mode == mode && strings.Contains(stderr, p.text) {
			return p.err
		}
	}
	return errReport
}
