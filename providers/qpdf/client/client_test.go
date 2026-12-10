package client

import (
	"errors"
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
		{"weak crypto", modeNormal, "qpdf: refusing to write a file with weak crypto", CodeWeakCryptoRefused},
		{"invalid parameter", modeNormal, "qpdf: invalid parameter to rotate (angle must be a multiple of 90): 45", string(contract.UsageInvalid)},
		{"bad argument", modeNormal, "qpdf: unrecognized argument --not-a-qpdf-flag", string(contract.UsageInvalid)},
		{"bad syntax", modeNormal, "qpdf: --bits must be given as --bits={128,256,40}", string(contract.UsageInvalid)},
		{"same input output", modeNormal, "qpdf: input file and output file are the same; use --replace-input to intentionally overwrite the input file", string(contract.UsageInvalid)},
		{"check summary", modeCheck, "qpdf: errors detected", CodeCheckFailed},
		{"check error", modeCheck, "ERROR: file does not contain any pages", CodeCheckFailed},
		{"JSON offset in PDF filename", modeCheck, "qpdf: ./x: JSON: offset 7: y.pdf (encryption dictionary, offset 1018): unsupported encryption filter", string(contract.Runtime)},
		{"page label order fallback", modeNormal, "qpdf: page label specifications must be in order by first page", string(contract.UsageInvalid)},
		{"MIME type fallback", modeNormal, "qpdf: mime type should be specified as type/subtype", string(contract.UsageInvalid)},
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

func TestJSONInputErrorsRequireTheJSONOperand(t *testing.T) {
	const pdfError = "qpdf: ./x: JSON: offset 7: y.pdf (encryption dictionary, offset 1018): unsupported encryption filter"
	const badJSON = "./bad: JSON: offset 7: file.json"
	for _, tc := range []struct {
		name, input, pdf, stderr, code string
		mode                           exitMode
	}{
		{name: "invalid JSON", input: badJSON, stderr: "WARNING: qpdf object was not seen\nqpdf: " + badJSON + ": errors found in JSON", code: CodeInvalidJSON},
		{name: "invalid syntax", input: badJSON, stderr: "qpdf: " + badJSON + ": JSON: offset 13: invalid keyword garbage", code: CodeInvalidJSON},
		{name: "PDF read", stderr: pdfError, code: string(contract.Runtime)},
		{name: "PDF schema test", stderr: pdfError, mode: modeJSONSchema, code: string(contract.Runtime)},
		{name: "PDF update", input: "./clean.json", stderr: pdfError, code: string(contract.Runtime)},
		{name: "PDF starts with JSON path", input: "./x", pdf: "./x: JSON: offset 7: y.pdf", stderr: pdfError, code: string(contract.Runtime)},
		{name: "PDF update summary", input: "./clean.json", stderr: "qpdf: ./x.pdf: errors found in JSON", code: string(contract.Runtime)},
		{name: "open failure", input: badJSON, stderr: "qpdf: open " + badJSON + ": Permission denied", code: string(contract.Runtime)},
		{name: "rename failure", input: badJSON, stderr: "qpdf: rename from.json " + badJSON + ": Permission denied", code: string(contract.Runtime)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mapExit(tc.mode, rawResult{exit: 2, stderr: []byte(tc.stderr), jsonInputArg: tc.input, pdfInputArg: tc.pdf})
			assertCode(t, err, tc.code)
		})
	}
}

func TestStderrJSONOffsetRequiresASCIIDigits(t *testing.T) {
	for _, suffix := range []string{": bad keyword", "-1: bad keyword", "١: bad keyword", "9x: bad keyword", "9 without a delimiter"} {
		t.Run(suffix, func(t *testing.T) {
			line := "qpdf: input: JSON: offset " + suffix
			_, err := mapExit(modeNormal, rawResult{exit: 2, stderr: []byte(line), jsonInputArg: "input"})
			assertCode(t, err, string(contract.Runtime))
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

func TestShowEncryptionRejectsIncorrectPasswordOnStdout(t *testing.T) {
	dir := t.TempDir()
	input := stubFixture(t, dir, "encrypted.pdf", "")
	useQPDFStub(t, dir, "#!/bin/sh\nprintf 'Incorrect password supplied\\nR = 6\\nP = -4\\n'\n")
	_, err := NewDirect().ShowEncryption(t.Context(), ShowEncryptionReq{Input: input})
	assertCode(t, err, CodeInvalidPassword)
}

func TestClientRejectsInvalidWriteOptionsBeforeCheckingInput(t *testing.T) {
	client := NewDirect()
	_, err := client.SetPageLabels(t.Context(), SetLabelsReq{Specs: []string{"1:D", "3:D", "2:D"}})
	var usage *UsageError
	if !errors.As(err, &usage) || usage.Name != "spec" || usage.HintKey != "page_label_order" {
		t.Fatalf("expected a page label order error, got %#v", err)
	}
	_, err = client.AddAttachment(t.Context(), AddAttachmentReq{File: "payload", MIMEType: "foo"})
	if !errors.As(err, &usage) || usage.Name != "mimetype" || usage.HintKey != "mimetype" {
		t.Fatalf("expected a MIME type error, got %#v", err)
	}
}
