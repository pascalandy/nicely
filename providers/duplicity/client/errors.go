package client

import "strings"

type stderrRule struct {
	pattern string
	err     error
	source  string
}

// Each pattern cites an experiment recorded in providers/duplicity/intake.toml.
var stderrRules = []stderrRule{
	// intake.toml [[experiments]]: restore --path-to-restore=nope exits 19 with
	// "nope not found in archive - no files restored."
	{pattern: "not found in archive", err: ErrInvalid, source: "intake.toml:restore-missing-path"},
}

func mapStderr(stderr []byte) error {
	msg := string(stderr)
	for _, rule := range stderrRules {
		if strings.Contains(msg, rule.pattern) {
			return rule.err
		}
	}
	return errFailed
}
