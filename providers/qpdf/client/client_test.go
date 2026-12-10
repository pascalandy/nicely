package client

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestStderrCodes(t *testing.T) {
	cases := []struct {
		name string
		mode exitMode
		text string
		code string
	}{
		{"missing file", modeNormal, "qpdf: open missing.pdf: No such file or directory", CodeFileNotFound},
		{"bad password", modeNormal, "qpdf: bad.pdf: invalid password", CodeInvalidPassword},
		{"no trailer", modeNormal, "qpdf: unable to find trailer dictionary while recovering damaged file", CodeInvalidPDF},
		{"damaged", modeNormal, "WARNING: bad.pdf: file is damaged", CodeInvalidPDF},
		{"no header", modeNormal, "WARNING: bad.pdf: can't find PDF header", CodeInvalidPDF},
		{"no attachment", modeNormal, "qpdf: attachment missing-key not found", CodeAttachmentNotFound},
		{"attachment noise", modeNormal, "WARNING: attachment x\nqpdf: input not found", string(contract.Runtime)},
		{"invalid JSON", modeNormal, "qpdf: input.json: errors found in JSON", CodeInvalidJSON},
		{"weak crypto", modeNormal, "qpdf: refusing to write a file with weak crypto", CodeWeakCryptoRefused},
		{"invalid range", modeNormal, "qpdf: parsing numeric range for input.pdf", string(contract.UsageInvalid)},
		{"out of range", modeNormal, "qpdf: number 99 out of range", string(contract.UsageInvalid)},
		{"invalid parameter", modeNormal, "qpdf: invalid parameter to rotate: 45", string(contract.UsageInvalid)},
		{"bad argument", modeNormal, "qpdf: unrecognized argument --example", string(contract.UsageInvalid)},
		{"bad syntax", modeNormal, "qpdf: --bits must be given as --bits={128,256,40}", string(contract.UsageInvalid)},
		{"same input output", modeNormal, "qpdf: input file and output file are the same", string(contract.UsageInvalid)},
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
		{name: "normal known error", exit: 2, stderr: "invalid password", code: CodeInvalidPassword},
		{name: "normal unknown error", exit: 2, stderr: "unknown", code: runtimeCode},
		{name: "normal warnings", exit: 3, stderr: "warning one\nwarning two\n", warnings: []string{"warning one", "warning two"}},
		{name: "hidden warnings", exit: 3, warnings: []string{"qpdf reported warnings"}},
		{name: "normal unexpected exit", exit: 75, stderr: "invalid password", code: runtimeCode},
		{name: "check success", mode: modeCheck},
		{name: "check warnings", mode: modeCheck, exit: 3, stderr: "warning", warnings: []string{"warning"}},
		{name: "check known error", mode: modeCheck, exit: 2, stderr: "invalid password", code: CodeInvalidPassword},
		{name: "check failed stdout", mode: modeCheck, exit: 2, stdout: "ERROR: file does not contain any pages", code: CodeCheckFailed},
		{name: "check unknown error", mode: modeCheck, exit: 2, stderr: "unknown", code: runtimeCode},
		{name: "check unexpected exit", mode: modeCheck, exit: 1, stderr: "qpdf: errors detected", code: runtimeCode},
		{name: "encrypted probe yes", mode: modeIsEncrypted},
		{name: "encrypted probe no", mode: modeIsEncrypted, exit: 2},
		{name: "encrypted probe known error", mode: modeIsEncrypted, exit: 2, stderr: "No such file or directory", code: CodeFileNotFound},
		{name: "encrypted probe unknown error", mode: modeIsEncrypted, exit: 2, stderr: "\n", code: runtimeCode},
		{name: "encrypted probe unexpected exit", mode: modeIsEncrypted, exit: 3, code: runtimeCode},
		{name: "password probe required", mode: modeRequiresPassword},
		{name: "password probe unencrypted", mode: modeRequiresPassword, exit: 2},
		{name: "password probe valid", mode: modeRequiresPassword, exit: 3},
		{name: "password probe known error", mode: modeRequiresPassword, exit: 2, stderr: "No such file or directory", code: CodeFileNotFound},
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

func TestLiveClientRead(t *testing.T) {
	c, dir, pdf := onePagePDF(t)
	ctx := t.Context()
	count, err := c.PageCount(ctx, ProbeReq{Input: pdf})
	if err != nil || count.Pages != 1 || len(count.Warnings) != 0 {
		t.Fatalf("PageCount = %+v, %v", count, err)
	}
	exported, err := c.JSONExport(ctx, JSONExportReq{Input: pdf})
	if err != nil || exported.Version != 2 || len(exported.Data["pages"]) == 0 || len(exported.Warnings) != 0 {
		t.Fatalf("JSONExport version = %d, %v", exported.Version, err)
	}
	encrypted, err := c.IsEncrypted(ctx, ProbeReq{Input: pdf})
	if err != nil || encrypted.Encrypted {
		t.Fatalf("IsEncrypted = %+v, %v", encrypted, err)
	}
	check, err := c.Check(ctx, CheckReq{Input: pdf})
	if err != nil || check.PDFVersion != "1.4" || check.Encrypted || check.Linearized || len(check.Messages) == 0 {
		t.Fatalf("Check = %+v, %v", check, err)
	}
	pages, err := c.ShowPages(ctx, ShowPagesReq{Input: pdf, WithImages: true})
	if err != nil || len(pages.Pages) != 1 || pages.Pages[0].Number != 1 || len(pages.Pages[0].Contents) != 1 {
		t.Fatalf("ShowPages = %+v, %v", pages, err)
	}
	content := pages.Pages[0].Contents[0]
	obj, err := c.ShowObject(ctx, ShowObjectReq{
		Input: pdf, Object: fmt.Sprintf("%d,%d", content.Object, content.Generation), FilteredStreamData: true,
	})
	if err != nil || string(obj.Data) != "q Q" {
		t.Fatalf("filtered ShowObject = %q, %v", obj.Data, err)
	}
	xref, err := c.ShowXref(ctx, ProbeReq{Input: pdf})
	if err != nil || !slices.ContainsFunc(xref.Entries, func(e XrefEntry) bool {
		return e.Ref == content && e.Offset > 0
	}) {
		t.Fatalf("ShowXref = %+v, %v", xref, err)
	}
	linear := filepath.Join(dir, "linear.pdf")
	if _, err := c.Linearize(ctx, SimpleWriteReq{Input: pdf, Output: linear}); err != nil {
		t.Fatal(err)
	}
	report, err := c.Linearization(ctx, LinearizationReq{Input: linear, Show: true})
	if err != nil || !report.Linearized || !report.Valid || report.Details == "" {
		t.Fatalf("Linearization = %+v, %v", report, err)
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
