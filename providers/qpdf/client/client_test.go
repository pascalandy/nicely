package client

import (
	"errors"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

// These fixtures use stderr lines captured from qpdf 12.4.2.
func TestStderrCodes(t *testing.T) {
	const recovery = "WARNING: damaged.pdf: file is damaged\nWARNING: damaged.pdf: can't find startxref\nWARNING: damaged.pdf: Attempting to reconstruct cross-reference table\n"
	cases := []struct {
		name string
		mode exitMode
		text string
		code string
	}{
		{"missing file", modeNormal, "qpdf: open missing.pdf: No such file or directory", CodeFileNotFound},
		{"bad password", modeNormal, "qpdf: enc.pdf: invalid password", CodeInvalidPassword},
		{"no trailer", modeNormal, "qpdf: bad-header.pdf: unable to find trailer dictionary while recovering damaged file", CodeInvalidPDF},
		{"failed reconstruction", modeCheck, "WARNING: damaged-no-pages.pdf: file is damaged\nWARNING: damaged-no-pages.pdf: can't find startxref\nWARNING: damaged-no-pages.pdf: Attempting to reconstruct cross-reference table\nqpdf: damaged-no-pages.pdf: unable to find any pages while recovering damaged file\n", CodeInvalidPDF},
		{"bad header with recovery off", modeCheck, "WARNING: bad-header.pdf: can't find PDF header\nqpdf: bad-header.pdf: can't find startxref\n", CodeInvalidPDF},
		{"warning before page error", modeNormal, recovery + "qpdf: parsing numeric range for damaged.pdf: error at * in numeric range *99: number 99 out of range\n", string(contract.UsageInvalid)},
		{"warning before missing attachment", modeNormal, recovery + "qpdf: attachment nope not found\n", CodeAttachmentNotFound},
		{"no attachment", modeNormal, "qpdf: attachment nope not found", CodeAttachmentNotFound},
		{"unknown terminal error", modeNormal, "qpdf: empty input can't be used since input file has already been given", string(contract.Runtime)},
		{"warning before permission denied", modeNormal, recovery + "qpdf: open ro/p-1.pdf: Permission denied\n", string(contract.Runtime)},
		{"invalid JSON", modeNormal, "WARNING: input.json: \"qpdf\" object was not seen\nqpdf: input.json: errors found in JSON\n", CodeInvalidJSON},
		{"malformed JSON syntax", modeNormal, recovery + "qpdf: bad.json: JSON: offset 7: invalid keyword garbage\n", CodeInvalidJSON},
		{"weak crypto", modeNormal, "qpdf: refusing to write a file with weak crypto", CodeWeakCryptoRefused},
		{"invalid parameter", modeNormal, "qpdf: invalid parameter to rotate (angle must be a multiple of 90): 45", string(contract.UsageInvalid)},
		{"bad argument", modeNormal, "qpdf: unrecognized argument --not-a-qpdf-flag", string(contract.UsageInvalid)},
		{"bad syntax", modeNormal, "qpdf: --bits must be given as --bits={128,256,40}", string(contract.UsageInvalid)},
		{"same input output", modeNormal, "qpdf: input file and output file are the same; use --replace-input to intentionally overwrite the input file", string(contract.UsageInvalid)},
		{"check summary", modeCheck, "qpdf: errors detected", CodeCheckFailed},
		{"check error", modeCheck, "ERROR: file does not contain any pages", CodeCheckFailed},
		{"check summary on write", modeNormal, "qpdf: errors detected", string(contract.Runtime)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mapExit(tc.mode, rawResult{exit: 2, stderr: []byte(tc.text)})
			assertCode(t, err, tc.code)
		})
	}
}

func TestStderrFilenameCollisions(t *testing.T) {
	phrases := []string{
		": No such file or directory",
		": invalid password",
		": unable to find trailer dictionary while recovering damaged file",
		"unable to find any pages while recovering damaged file",
		": unable to find /Root dictionary",
		": can't find startxref",
		": xref not found",
		"qpdf: attachment sample not found",
		": errors found in JSON",
		": JSON: offset 7: invalid keyword garbage",
		"QPDFJob didn't create JSON that complies with its own rules.",
		"refusing to write a file with weak crypto",
		"parsing numeric range",
		"out of range",
		"invalid parameter",
		"unrecognized argument",
		"qpdf: A PDF with a non-empty user password; you must also give the --allow-insecure option before the -- that follows --encrypt.",
		"qpdf: --bits must be given as --bits={128,256,40}",
		"input file and output file are the same",
		"qpdf: errors detected",
		"ERROR: file does not contain any pages",
		"qpdf: the deterministic-id option is incompatible with encrypted output files",
		"qpdf: QPDFWriter: unable to generated a deterministic ID because the file to be written is encrypted",
		"qpdf: input.pdf already has attachments with the following keys: sample; use --replace to replace or --key to specify a different key",
		"qpdf: page label spec: page 5 is more than the total number of pages (3)",
	}
	for _, phrase := range phrases {
		t.Run(phrase, func(t *testing.T) {
			line := "qpdf: open ./" + phrase + ".pdf: Permission denied"
			_, err := mapExit(modeCheck, rawResult{exit: 2, stderr: []byte(line)})
			assertCode(t, err, string(contract.Runtime))
		})
	}
}

func TestStderrJSONOffsetRequiresASCIIDigits(t *testing.T) {
	for _, suffix := range []string{": bad keyword", "-1: bad keyword", "١: bad keyword", "9x: bad keyword", "9 without a delimiter"} {
		t.Run(suffix, func(t *testing.T) {
			line := "qpdf: input: JSON: offset " + suffix
			_, err := mapExit(modeNormal, rawResult{exit: 2, stderr: []byte(line)})
			assertCode(t, err, string(contract.Runtime))
		})
	}
}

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
		{name: "schema failure on success", stderr: "QPDFJob didn't create JSON that complies with its own rules.\n", code: CodeInvalidJSON},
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

func assertCode(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	var coded interface{ Code() string }
	if !errors.As(err, &coded) || coded.Code() != want {
		t.Fatalf("expected code %s, got %T (%v)", want, err, err)
	}
}
