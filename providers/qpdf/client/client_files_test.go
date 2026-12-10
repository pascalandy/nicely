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
	input := stubFixture(t, dir, "example.pdf", "")
	_, err := c.Check(ctx, CheckReq{Input: input})
	assertMalformed(t, err, "check output")
	_, err = c.PageCount(ctx, ProbeReq{Input: input})
	assertMalformed(t, err, "page count")
	_, err = c.JSONExport(ctx, JSONExportReq{Input: input})
	assertMalformed(t, err, "JSON output")
	_, err = c.ShowPages(ctx, ShowPagesReq{Input: input})
	assertMalformed(t, err, "page header")
	_, err = c.ShowXref(ctx, ProbeReq{Input: input})
	assertMalformed(t, err, "xref entry")
	_, err = c.ListAttachments(ctx, ProbeReq{Input: input})
	assertMalformed(t, err, "attachment list")
	_, err = c.ListAttachments(ctx, ProbeReq{Input: input, Common: CommonOpts{Verbose: true}})
	assertMalformed(t, err, "verbose attachment list")
	for _, field := range []string{"method", "permission", "key"} {
		_, err = c.ShowEncryption(ctx, ShowEncryptionReq{Input: stubFixture(t, dir, field+".pdf", ""), ShowKey: true})
		assertMalformed(t, err, "encryption "+field)
	}
	_, err = c.Linearization(ctx, LinearizationReq{Input: input})
	assertMalformed(t, err, "linearization output")
	_, err = c.PageSplit(ctx, PageSplitReq{Input: input, Output: "split.pdf"})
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
	input := stubFixture(t, dir, "input.pdf", "")
	_, err := NewDirect().Decrypt(t.Context(), SimpleWriteReq{Input: input, Output: dest})
	assertCode(t, err, CodeInvalidPDF)
	data, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(data, want) {
		t.Fatalf("expected original output, got %q, %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 3 {
		t.Fatalf("expected only stub, input, and destination, got %v, %v", entries, err)
	}
}

func TestPageSplitRejectsMalformedMiddleLine(t *testing.T) {
	dir := t.TempDir()
	input := stubFixture(t, dir, "input.pdf", "")
	script := `#!/bin/sh
printf 'qpdf: wrote file ./split-1.pdf\nqpdf: wrote file ./split-oops.pdf\nqpdf: wrote file ./split-3.pdf\n'
`
	useQPDFStub(t, dir, script)
	_, err := NewDirect().PageSplit(t.Context(), PageSplitReq{Input: input, Output: "split.pdf"})
	assertMalformed(t, err, "split output")
}

func TestJSONExportRejectsSchemaFailureWithZeroExit(t *testing.T) {
	dir := t.TempDir()
	input := stubFixture(t, dir, "input.pdf", "")
	script := `#!/bin/sh
case "$*" in
*--test-json-schema*) ;;
*) exit 77 ;;
esac
printf '{"version":2}\n'
printf "QPDFJob didn't create JSON that complies with its own rules.\n" >&2
exit 0
`
	useQPDFStub(t, dir, script)
	_, err := NewDirect().JSONExport(t.Context(), JSONExportReq{Input: input, TestJSONSchema: true})
	assertCode(t, err, CodeInvalidJSON)
}

func TestInlinePasswordsUsePrivateArgumentFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	input := stubFixture(t, dir, "input.pdf", "")
	owner := stubFixture(t, dir, "owner.txt", "test owner\n")
	script := `#!/bin/sh
[ "$#" -eq 1 ] || exit 70
case "$1" in
@*) file=${1#@} ;;
*) exit 71 ;;
esac
printf '%s' "$file" > "$TMPDIR/used-argfile"
cp -p "$file" "$TMPDIR/observed-args"
`
	useQPDFStub(t, dir, script)
	_, err := NewDirect().Encrypt(t.Context(), EncryptReq{
		Input: input, Output: filepath.Join(dir, "output.pdf"), OwnerPasswordFile: owner,
	})
	if err != nil {
		t.Fatal(err)
	}
	observed := filepath.Join(dir, "observed-args")
	data, err := os.ReadFile(observed)
	if err != nil || !bytes.Contains(data, []byte("\n--owner-password=test owner\n")) {
		t.Fatalf("missing password in argument file: %v", err)
	}
	info, err := os.Stat(observed)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("argument file mode = %o, want 600", info.Mode().Perm())
	}
	path, err := os.ReadFile(filepath.Join(dir, "used-argfile"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(string(path)); !os.IsNotExist(err) {
		t.Fatalf("argument file remains after qpdf finished: %v", err)
	}
}

func TestInlinePasswordsRejectArgumentsWithLineBreaks(t *testing.T) {
	dir := t.TempDir()
	owner := stubFixture(t, dir, "owner.txt", "test owner\n")
	useQPDFStub(t, dir, "#!/bin/sh\nexit 77\n")
	for _, inputName := range []string{"new\nline.pdf", "carriage\rreturn.pdf"} {
		_, err := NewDirect().Encrypt(t.Context(), EncryptReq{
			Input: stubFixture(t, dir, inputName, ""), Output: filepath.Join(dir, "output.pdf"),
			OwnerPasswordFile: owner,
		})
		assertCode(t, err, string(contract.UsageInvalid))
	}
}

func useQPDFStub(t *testing.T, dir, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "qpdf"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func stubFixture(t *testing.T, dir, name, contents string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
