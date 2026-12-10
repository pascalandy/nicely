package client

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

const pageFixture = `{"qpdf":[{"jsonversion":2,"pdfversion":"1.4"},{
  "obj:1 0 R":{"value":{"/Type":"/Catalog","/Pages":"2 0 R"}},
  "obj:2 0 R":{"value":{"/Type":"/Pages","/Kids":["3 0 R"],"/Count":1}},
  "obj:3 0 R":{"value":{"/Type":"/Page","/Parent":"2 0 R","/MediaBox":[0,0,100,100],"/Resources":{},"/Contents":"4 0 R"}},
  "obj:4 0 R":{"stream":{"dict":{},"data":"cSBR"}},
  "trailer":{"value":{"/Root":"1 0 R","/Size":5}}
}]}`

func onePagePDF(t *testing.T) (*Client, string, string) {
	t.Helper()
	target := os.Getenv("NCLY_TEST_TARGET")
	if target == "" {
		t.Skip("set NCLY_TEST_TARGET to run live qpdf client tests")
	}
	if _, err := exec.LookPath("qpdf"); err != nil {
		t.Fatalf("qpdf is unavailable on PATH: %v", err)
	}
	dir, err := os.MkdirTemp(target, "qpdf-client-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	input := filepath.Join(dir, "one.json")
	writeFixture(t, input, []byte(pageFixture))
	pdf := filepath.Join(dir, "one.pdf")
	c := NewDirect()
	result, err := c.JSONCreate(t.Context(), JSONCreateReq{Input: input, Output: pdf})
	if err != nil || result.Output != pdf || len(result.Warnings) != 0 {
		t.Fatalf("JSONCreate = %+v, %v", result, err)
	}
	return c, dir, pdf
}

func TestLiveClientSplitFiles(t *testing.T) {
	c, dir, pdf := onePagePDF(t)
	ctx := t.Context()
	three := filepath.Join(dir, "three.pdf")
	_, err := c.PageSelect(ctx, PageSelectReq{
		Input: pdf, Output: three, Sources: []PageSource{{File: ".", Range: "1,1,1", UseFlagSyntax: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(dir, "split-9-9.PDF"), []byte("another file"))
	split, err := c.PageSplit(ctx, PageSplitReq{Input: three, Output: filepath.Join(dir, "split.PDF"), PagesPerFile: 2})
	want := []string{filepath.Join(dir, "split-1-2.PDF"), filepath.Join(dir, "split-3-3.PDF")}
	if err != nil || !slices.Equal(split.Files, want) {
		t.Fatalf("PageSplit = %+v, %v", split, err)
	}
	for i, file := range split.Files {
		count, err := c.PageCount(ctx, ProbeReq{Input: file})
		if err != nil || count.Pages != 2-i {
			t.Fatalf("split file %d has page count %+v, %v", i, count, err)
		}
	}
}

func TestLiveClientAttachmentBytes(t *testing.T) {
	c, dir, pdf := onePagePDF(t)
	ctx := t.Context()
	list, err := c.ListAttachments(ctx, ProbeReq{Input: pdf})
	if err != nil || len(list.Attachments) != 0 {
		t.Fatalf("empty ListAttachments = %+v, %v", list, err)
	}
	input := filepath.Join(dir, "asset.bin")
	data := []byte{0, 1, 255, 10, 0, 32}
	writeFixture(t, input, data)
	attached := filepath.Join(dir, "attached.pdf")
	key := "a\n b -> c"
	if _, err := c.AddAttachment(ctx, AddAttachmentReq{Input: pdf, Output: attached, File: input, Key: key}); err != nil {
		t.Fatal(err)
	}
	list, err = c.ListAttachments(ctx, ProbeReq{Input: attached, Common: CommonOpts{Verbose: true}})
	if err != nil || len(list.Attachments) != 1 || list.Attachments[0].Key != key {
		t.Fatalf("ListAttachments = %+v, %v", list, err)
	}
	output := filepath.Join(dir, "export.bin")
	result, err := c.ExportAttachment(ctx, ExportAttachmentReq{Input: attached, Output: output, Key: key})
	if err != nil || result.Attachment != key || result.Output != output || result.Bytes != len(data) {
		t.Fatalf("ExportAttachment = %+v, %v", result, err)
	}
	_, err = c.ExportAttachment(ctx, ExportAttachmentReq{Input: attached, Output: output, Key: "missing"})
	assertCode(t, err, CodeAttachmentNotFound)
	got, err := os.ReadFile(output)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("exported bytes = %v, %v", got, err)
	}
}

func TestLiveClientPasswordProbe(t *testing.T) {
	c, dir, pdf := onePagePDF(t)
	ctx := t.Context()
	userFile := filepath.Join(dir, "user")
	ownerFile := filepath.Join(dir, "owner")
	writeFixture(t, userFile, []byte("fixture-"+t.Name()+"\r\nignored"))
	writeFixture(t, ownerFile, []byte("other-"+t.Name()))
	out := filepath.Join(dir, "encrypted.pdf")
	_, err := c.Encrypt(ctx, EncryptReq{Input: pdf, Output: out, Bits: 256, UserPasswordFile: userFile, OwnerPasswordFile: ownerFile})
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := c.IsEncrypted(ctx, ProbeReq{Input: out})
	if err != nil || !encrypted.Encrypted {
		t.Fatalf("IsEncrypted = %+v, %v", encrypted, err)
	}
	required, err := c.RequiresPassword(ctx, ProbeReq{Input: out})
	if err != nil || required != (PasswordProbeResult{Encrypted: true, PasswordRequired: true}) {
		t.Fatalf("RequiresPassword = %+v, %v", required, err)
	}
	writeFixture(t, userFile, []byte("fixture-"+t.Name()+"\r\n"))
	common := CommonOpts{PasswordFile: userFile, WarningExit0: true}
	probe, err := c.RequiresPassword(ctx, ProbeReq{Input: out, Common: common})
	if err != nil || probe != (PasswordProbeResult{Encrypted: true, PasswordValid: true}) {
		t.Fatalf("RequiresPassword with a password file = %+v, %v", probe, err)
	}
	check, err := c.Check(ctx, CheckReq{Input: out, Common: common})
	if err != nil || !check.Encrypted {
		t.Fatalf("encrypted Check = %+v, %v", check, err)
	}
	info, err := c.ShowEncryption(ctx, ShowEncryptionReq{Input: out, Common: common})
	if err != nil || !info.Encrypted || info.StreamMethod != "AESv3" || info.EncryptionKey != "" {
		t.Fatalf("ShowEncryption did not report AESv3 without an encryption key: %v", err)
	}
	_, err = c.Check(ctx, CheckReq{Input: out})
	assertCode(t, err, CodeInvalidPassword)
}

func TestLiveClientLinearizationWarnings(t *testing.T) {
	c, dir, pdf := onePagePDF(t)
	ctx := t.Context()
	linear := filepath.Join(dir, "linear.pdf")
	if _, err := c.Linearize(ctx, SimpleWriteReq{Input: pdf, Output: linear}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(linear)
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Replace(data, []byte("/N 1 "), []byte("/N 2 "), 1)
	if bytes.Equal(damaged, data) {
		t.Fatal("linearization dictionary lacks the expected page count")
	}
	writeFixture(t, linear, damaged)
	report, err := c.Linearization(ctx, LinearizationReq{Input: linear})
	if err != nil || !report.Linearized || report.Valid || len(report.Warnings) == 0 {
		t.Fatalf("Linearization = %+v, %v", report, err)
	}
	report, err = c.Linearization(ctx, LinearizationReq{Input: linear, Common: CommonOpts{WarningExit0: true}})
	if err != nil || !report.Linearized || report.Valid || len(report.Warnings) != 0 {
		t.Fatalf("Linearization with warnings suppressed = %+v, %v", report, err)
	}
}

func TestMalformedStdout(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "qpdf")
	const script = "#!/bin/sh\n[ \"$LC_ALL\" = C ] || exit 75\ncase \"$2\" in\n--check) exit 0;;\n--show-npages) printf '2 pages\\n';;\n--json) printf '{\"version\":2} trailing';;\nesac\n"
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("LC_ALL", "POSIX")
	c := NewDirect()
	ctx := t.Context()
	_, err := c.Check(ctx, CheckReq{Input: "example.pdf"})
	assertMalformed(t, err, "check output")
	_, err = c.PageCount(ctx, ProbeReq{Input: "example.pdf"})
	assertMalformed(t, err, "page count")
	_, err = c.JSONExport(ctx, JSONExportReq{Input: "example.pdf"})
	assertMalformed(t, err, "JSON output")
}

func assertMalformed(t *testing.T, err error, output string) {
	t.Helper()
	assertCode(t, err, string(contract.Runtime))
	if err.Error() != "qpdf returned malformed "+output {
		t.Fatalf("expected malformed %s, got %v", output, err)
	}
}

func writeFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
