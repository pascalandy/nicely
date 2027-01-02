package client

import (
	"errors"
	"strings"

	"github.com/pascalandy/nicely/sdk/contract"
)

var (
	ErrInput    = errors.New("invalid local pair")
	ErrUID      = errors.New("unreliable item UID")
	ErrOutput   = errors.New("unavailable output")
	ErrConflict = errors.New("conflicting changes on both sides")
	ErrResult   = errors.New("unexpected vdirsyncer result")
)

// Failure wraps an SDK wrap failure outcome such as PREREQ_MISSING or cancellation.
type Failure struct{ Outcome contract.Outcome }

func (f *Failure) Error() string { return "vdirsyncer failed" }

type stderrRule struct {
	verb      string
	pattern   string
	onSuccess bool
	err       error
}

// stderrRules is the single table mapping vdirsyncer 0.21.0 stderr patterns to typed errors.
// Every pattern cites an experiment recorded in providers/vdirsyncer/intake.toml.
var stderrRules = []stderrRule{
	// intake.toml: sync item conflict (SyncConflict in vdirsyncer/cli/utils.py)
	{verb: "sync", pattern: "One item changed on both sides.", err: ErrConflict},
	// intake.toml: sync duplicate UID conflict (IdentConflict in vdirsyncer/cli/utils.py)
	{verb: "sync", pattern: "contains multiple items with the same UID", err: ErrConflict},
	// intake.toml: metasync metadata conflict on displayname (MetaSyncConflict)
	{verb: "metasync", pattern: "Unknown error occurred for demo: displayname", err: ErrConflict},
	// intake.toml: metasync metadata conflict on color (MetaSyncConflict)
	{verb: "metasync", pattern: "Unknown error occurred for demo: color", err: ErrConflict},
	// intake.toml: metasync metadata conflict on description (MetaSyncConflict)
	{verb: "metasync", pattern: "Unknown error occurred for demo: description", err: ErrConflict},
	// intake.toml: defensive exit-lies guard if vdirsyncer logs error/critical with exit 0
	{pattern: "\nerror: ", onSuccess: true, err: ErrResult},
	{pattern: "\ncritical: ", onSuccess: true, err: ErrResult},
}

func mapProcessResult(verb string, exitCode int, stderr []byte) error {
	text := "\n" + string(stderr)
	for _, rule := range stderrRules {
		if exitCode == 0 && !rule.onSuccess {
			continue
		}
		if (rule.verb == "" || rule.verb == verb) && strings.Contains(text, rule.pattern) {
			return rule.err
		}
	}
	if exitCode != 0 {
		return ErrResult
	}
	return nil
}
