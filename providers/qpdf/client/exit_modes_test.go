package client

import (
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestExitModes(t *testing.T) {
	const runtimeCode = string(contract.Runtime)
	cases := []struct {
		name     string
		mode     exitMode
		exit     int
		stderr   string
		stdout   string
		code     string
		warnings []string
	}{
		{name: "normal success"},
		{name: "schema failure on success", mode: modeJSONSchema, stderr: "QPDFJob didn't create JSON that complies with its own rules.\n", code: CodeInvalidJSON},
		{name: "schema warning outside JSON mode", stderr: "QPDFJob didn't create JSON that complies with its own rules.\n"},
		{name: "normal known error", exit: 2, stderr: "qpdf: enc.pdf: invalid password", code: CodeInvalidPassword},
		{name: "normal unknown error", exit: 2, stderr: "unknown", code: runtimeCode},
		{name: "normal warnings", exit: 3, stderr: "warning one\nwarning two\n", warnings: []string{"warning one", "warning two"}},
		{name: "hidden warnings", exit: 3, warnings: []string{""}},
		{name: "normal unexpected exit", exit: 75, stderr: "qpdf: enc.pdf: invalid password", code: runtimeCode},
		{name: "check success", mode: modeCheck},
		{name: "check warnings", mode: modeCheck, exit: 3, stderr: "warning", warnings: []string{"warning"}},
		{name: "check known error", mode: modeCheck, exit: 2, stderr: "qpdf: enc.pdf: invalid password", code: CodeInvalidPassword},
		{name: "check failed error line", mode: modeCheck, exit: 2, stderr: "ERROR: file does not contain any pages", code: CodeCheckFailed},
		{name: "check unknown error", mode: modeCheck, exit: 2, stderr: "unknown", code: runtimeCode},
		{name: "check unexpected exit", mode: modeCheck, exit: 1, stderr: "qpdf: errors detected", code: runtimeCode},
		{name: "encrypted probe yes", mode: modeIsEncrypted},
		{name: "encrypted probe no", mode: modeIsEncrypted, exit: 2},
		{name: "encrypted probe known error", mode: modeIsEncrypted, exit: 2, stderr: "qpdf: open missing.pdf: No such file or directory", code: CodeFileNotFound},
		{name: "encrypted probe blank stderr", mode: modeIsEncrypted, exit: 2, stderr: "\n"},
		{name: "encrypted probe unknown error", mode: modeIsEncrypted, exit: 2, stderr: "unknown", code: runtimeCode},
		{name: "encrypted probe unexpected exit", mode: modeIsEncrypted, exit: 3, code: runtimeCode},
		{name: "password probe required", mode: modeRequiresPassword},
		{name: "password probe unencrypted", mode: modeRequiresPassword, exit: 2, stderr: "WARNING: damaged.pdf: file is damaged\n"},
		{name: "password probe valid", mode: modeRequiresPassword, exit: 3},
		{name: "password probe known error", mode: modeRequiresPassword, exit: 2, stderr: "qpdf: open missing.pdf: No such file or directory", code: CodeFileNotFound},
		{name: "password probe unknown error", mode: modeRequiresPassword, exit: 2, stderr: "unknown", code: runtimeCode},
		{name: "password probe noisy exit 3", mode: modeRequiresPassword, exit: 3, stderr: "warning", code: runtimeCode},
		{name: "password probe unexpected exit", mode: modeRequiresPassword, exit: 78, code: runtimeCode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			warnings, err := mapExit(tc.mode, rawResult{exit: tc.exit, stderr: []byte(tc.stderr), stdout: []byte(tc.stdout)})
			assertCode(t, err, tc.code)
			if !slices.Equal(warnings, tc.warnings) {
				t.Fatalf("warnings = %q, want %q", warnings, tc.warnings)
			}
		})
	}
}
