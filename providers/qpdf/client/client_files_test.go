package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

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
