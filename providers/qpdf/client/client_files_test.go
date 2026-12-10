package client

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestMalformedStdout(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "qpdf")
	const script = `#!/bin/sh
[ "$LC_ALL" = C ] || exit 75
case "$*" in
*--show-npages*) printf '2 pages\n';;
*--json*) printf '{"version":2} trailing';;
*--show-pages*) printf 'page one: 1 0 R\n';;
*--show-xref*) printf '1/0: revised; location = 12\n';;
*verbose*--list-attachments*) printf 'photo -> 1,0\n  filename changed: photo\n';;
*--list-attachments*) printf 'photo: 1,0\n';;
*method.pdf*) printf 'R = 6\nP = -4\nstream encryption method: revised\n';;
*permission.pdf*) printf 'R = 6\nP = -4\nmodify anything: maybe\n';;
*key.pdf*) printf 'R = 6\nP = -4\nEncryption key = broken\n';;
*--check-linearization*) printf 'linearization version changed\n';;
*--split-pages*) printf 'qpdf: created example-1.pdf\n';;
esac
`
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
	_, err = c.ShowPages(ctx, ShowPagesReq{Input: "example.pdf"})
	assertMalformed(t, err, "page header")
	_, err = c.ShowXref(ctx, ProbeReq{Input: "example.pdf"})
	assertMalformed(t, err, "xref entry")
	_, err = c.ListAttachments(ctx, ProbeReq{Input: "example.pdf"})
	assertMalformed(t, err, "attachment list")
	_, err = c.ListAttachments(ctx, ProbeReq{Input: "example.pdf", Common: CommonOpts{Verbose: true}})
	assertMalformed(t, err, "verbose attachment list")
	for _, field := range []string{"method", "permission", "key"} {
		_, err = c.ShowEncryption(ctx, ShowEncryptionReq{Input: field + ".pdf", ShowKey: true})
		assertMalformed(t, err, "encryption "+field)
	}
	_, err = c.Linearization(ctx, LinearizationReq{Input: "example.pdf"})
	assertMalformed(t, err, "linearization output")
	_, err = c.PageSplit(ctx, PageSplitReq{Input: "example.pdf", Output: "split.pdf"})
	assertMalformed(t, err, "split output")
}

func assertMalformed(t *testing.T, err error, output string) {
	t.Helper()
	assertCode(t, err, string(contract.Runtime))
	if err.Error() != "qpdf returned malformed "+output {
		t.Fatalf("expected malformed %s, got %v", output, err)
	}
}

func TestWriteFailureLeavesDestinationUntouched(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "qpdf")
	const script = `#!/bin/sh
for arg; do path="$arg"; done
printf 'partial' > "$path"
printf "qpdf: input.pdf: can't find startxref\n" >&2
exit 2
`
	if err := os.WriteFile(stub, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	dest := filepath.Join(dir, "out.pdf")
	want := []byte("original")
	if err := os.WriteFile(dest, want, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewDirect().Decrypt(t.Context(), SimpleWriteReq{Input: "input.pdf", Output: dest})
	assertCode(t, err, CodeInvalidPDF)
	data, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(data, want) {
		t.Fatalf("expected original output, got %q, %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected only stub and destination, got %v, %v", entries, err)
	}
}
