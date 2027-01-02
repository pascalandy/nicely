package client

import "strings"

// RecoveryError reports that replacing an existing destination failed and
// rolling back both failed. Backup is empty when its path cannot be verified.
type RecoveryError struct {
	Backup string
	Err    error
}

func (e *RecoveryError) Error() string {
	if e.Backup == "" {
		return "rollback failed; recovery location unverified"
	}
	if e.Err == nil {
		return "rollback failed; backup preserved at " + e.Backup
	}
	return "rollback failed (" + e.Err.Error() + "); backup preserved at " + e.Backup
}

func (e *RecoveryError) Unwrap() error { return e.Err }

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
