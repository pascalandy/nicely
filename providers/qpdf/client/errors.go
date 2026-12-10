package client

import (
	"fmt"
	"slices"
	"strings"
)

type exitMode uint8

const (
	modeNormal exitMode = iota
	modeCheck
	modeIsEncrypted
	modeRequiresPassword
)

type rawResult struct {
	exit         int
	stdout       []byte
	stderr       []byte
	passwordArgs bool
}

var stderrPatterns = []struct {
	match     func(string) bool
	makeError func(string) error
	checkOnly bool
	exitZero  bool
}{
	// intake.toml: missing-file experiment.
	{func(s string) bool { return strings.Contains(s, "No such file or directory") }, func(s string) error { return &FileNotFoundError{Reason: s} }, false, false},
	// intake.toml: wrong-password experiment.
	{func(s string) bool { return strings.Contains(s, "invalid password") }, func(s string) error { return &InvalidPasswordError{s} }, false, false},
	// intake.toml: damaged-file experiment.
	{func(s string) bool { return strings.Contains(s, "unable to find trailer dictionary") }, func(s string) error { return &InvalidPDFError{s} }, false, false},
	// intake.toml: missing-root.pdf with --suppress-recovery.
	{func(s string) bool { return strings.Contains(s, "unable to find /Root dictionary") }, func(s string) error { return &InvalidPDFError{s} }, false, false},
	// intake.toml: bad-header.pdf with --suppress-recovery.
	{func(s string) bool { return strings.Contains(s, "can't find PDF header") }, func(s string) error { return &InvalidPDFError{s} }, false, false},
	// intake.toml: damaged-xref.pdf with --suppress-recovery.
	{func(s string) bool { return strings.Contains(s, "can't find startxref") }, func(s string) error { return &InvalidPDFError{s} }, false, false},
	// intake.toml: xref-stream.pdf with --ignore-xref-streams.
	{func(s string) bool { return strings.Contains(s, "xref not found") }, func(s string) error { return &InvalidPDFError{s} }, false, false},
	// intake.toml: damaged-file experiment.
	{func(s string) bool { return strings.Contains(s, "file is damaged") }, func(s string) error { return &InvalidPDFError{s} }, false, false},
	// intake.toml: missing attachment experiment.
	{func(s string) bool { return strings.Contains(s, "attachment ") && strings.Contains(s, " not found") }, func(s string) error { return &AttachmentNotFoundError{s} }, false, false},
	// intake.toml: invalid JSON experiment.
	{func(s string) bool { return strings.Contains(s, "errors found in JSON") }, func(s string) error { return &InvalidJSONError{s} }, false, false},
	// intake.toml: JSON schema mismatch with exit 0.
	{func(s string) bool { return s == "QPDFJob didn't create JSON that complies with its own rules." }, func(s string) error { return &InvalidJSONError{s} }, false, true},
	// intake.toml: weak crypto experiment.
	{func(s string) bool { return strings.Contains(s, "refusing to write a file with weak crypto") }, func(s string) error { return &WeakCryptoRefusedError{s} }, false, false},
	// intake.toml: numeric range experiment.
	{func(s string) bool { return strings.Contains(s, "parsing numeric range") }, stderrUsage, false, false},
	// intake.toml: numeric range experiment.
	{func(s string) bool { return strings.Contains(s, "out of range") }, stderrUsage, false, false},
	// intake.toml: rotate experiment.
	{func(s string) bool { return strings.Contains(s, "invalid parameter") }, stderrUsage, false, false},
	// intake.toml: --not-a-qpdf-flag on blank.pdf.
	{func(s string) bool { return strings.Contains(s, "unrecognized argument") }, stderrUsage, false, false},
	// intake.toml: 256-bit encryption with an empty owner password.
	{func(s string) bool { return strings.Contains(s, "must also give the --allow-insecure option") }, insecureOwnerPassword, false, false},
	// intake.toml: invalid key length experiment.
	{func(s string) bool { return strings.Contains(s, "must be given as") }, stderrUsage, false, false},
	// intake.toml: identical input and output experiment.
	{func(s string) bool { return strings.Contains(s, "input file and output file are the same") }, stderrUsage, false, false},
	// intake.toml: empty PDF check experiment.
	{func(s string) bool { return strings.Contains(s, "qpdf: errors detected") }, func(s string) error { return &CheckFailedError{s} }, true, false},
	// intake.toml: empty PDF check experiment.
	{func(s string) bool { return strings.HasPrefix(s, "ERROR:") }, func(s string) error { return &CheckFailedError{s} }, true, false},
}

var probeAllowedStderr = []string{
	// intake.toml: multiline password-file probe. See TestLiveInspectPassword.
	"qpdf: WARNING: all but the first line of the password file are ignored\n",
}

func insecureOwnerPassword(detail string) error {
	return &UsageError{Name: "owner-password-file", Reason: detail, HintKey: "insecure_owner"}
}

func stderrUsage(detail string) error {
	return &UsageError{Reason: detail}
}

func mapExit(mode exitMode, raw rawResult) ([]string, error) {
	probe := mode == modeIsEncrypted || mode == modeRequiresPassword
	stderr := string(raw.stderr)
	if probe {
		for _, permitted := range probeAllowedStderr {
			stderr, _ = strings.CutPrefix(stderr, permitted)
		}
	}
	switch raw.exit {
	case 0:
		return nil, matchTerminalError(mode, raw, stderr)
	case 2:
		if probe && stderr == "" {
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
		if mode == modeRequiresPassword && stderr == "" {
			return nil, nil
		}
	}
	return nil, &RuntimeError{Reason: fmt.Sprintf("qpdf exited with status %d", raw.exit)}
}

func matchTerminalError(mode exitMode, raw rawResult, stderr string) error {
	lines := textLines(stderr)
	if raw.exit == 2 && mode == modeCheck {
		for line := range strings.SplitSeq(string(raw.stdout), "\n") {
			if _, check := strings.CutPrefix(line, "ERROR:"); check {
				lines = append(lines, line)
			}
		}
	}
	for _, pattern := range stderrPatterns {
		if pattern.checkOnly && mode != modeCheck || raw.exit == 0 && !pattern.exitZero {
			continue
		}
		for _, line := range lines {
			if (raw.exit == 2 && !terminalErrorLine(mode, line)) || !pattern.match(line) {
				continue
			}
			if raw.passwordArgs {
				line = "qpdf reported an error"
			}
			return pattern.makeError(line)
		}
	}
	return nil
}

func terminalErrorLine(mode exitMode, line string) bool {
	if rest, qpdf := strings.CutPrefix(line, "qpdf:"); qpdf {
		_, warning := strings.CutPrefix(strings.TrimSpace(rest), "WARNING:")
		return !warning
	}
	_, check := strings.CutPrefix(line, "ERROR:")
	return mode == modeCheck && check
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
