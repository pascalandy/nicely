package mupdftools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/mupdftools/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

const (
	probeLocked = `{"locked":true,"pdf":true,"pages":0,"encrypted":true,"repaired":false}`
	probeCut    = `{"locked":false,"pdf":true,"pages":2,"encrypted":false,"repaired":true}`
	probeImage  = `{"locked":false,"pdf":false,"pages":1,"encrypted":false,"repaired":false}`
)

func TestRefusesInBothModes(t *testing.T) {
	dir := t.TempDir()
	doc, taken := write(t, dir, "doc.pdf", "%PDF-1.7"), write(t, dir, "taken.pdf", "kept")
	long, empty, lines := write(t, dir, "long.txt", strings.Repeat("x", 128)), write(t, dir, "empty.txt", "\n"), write(t, dir, "lines.txt", "a\nb\n")
	comma, word := write(t, dir, "comma.txt", "a,b\n"), write(t, dir, "word.txt", "word\n")
	photo := write(t, dir, "photo.jpg", "\xff\xd8\xff\xd9")
	dash := write(t, dir, "-dash.pdf", "%PDF-1.7")
	if err := os.Symlink(doc, filepath.Join(dir, "alias.pdf")); err != nil {
		t.Fatal(err)
	}
	locked := write(t, dir, "locked.pdf", "%PDF-1.7")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.pdf")
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	own := func(code contract.Code) contract.Verdict {
		return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
	}
	for _, tc := range []struct {
		name, probe, body, path string
		args                    []string
		flags                   map[string]string
		want                    contract.Verdict
	}{
		{"missing input", probeOK, "", "clean", []string{filepath.Join(dir, "no.pdf"), out}, nil, own(client.CodeFileNotFound)},
		{"missing parent with ..", probeOK, "", "clean", []string{dir + "/no/../doc.pdf", out}, nil, own(client.CodeFileNotFound)},
		{"unreadable input", probeOK, "", "clean", []string{locked, out}, nil, own(client.CodePermissionDenied)},
		{"folder as input", probeOK, "", "clean", []string{dir, out}, nil, usage},
		{"locked input", probeLocked, "", "clean", []string{doc, out}, nil, own(client.CodePasswordRequired)},
		{"image as PDF", probeImage, "", "clean", []string{dash, out}, nil, own(client.CodeNotPDF)},
		{"no encryption", probeOK, "", "decrypt", []string{doc, out}, map[string]string{"password-file": word}, own(client.CodeNotEncrypted)},
		{"password with a comma", probeOK, "", "encrypt", []string{doc, out}, map[string]string{"user-password-file": comma, "owner-password-file": word}, usage},
		{"empty password", probeOK, "", "encrypt", []string{doc, out}, map[string]string{"user-password-file": empty, "owner-password-file": word}, usage},
		{"long password", probeOK, "", "encrypt", []string{doc, out}, map[string]string{"user-password-file": word, "owner-password-file": long}, usage},
		{"password with two lines", probeLocked, "", "decrypt", []string{doc, out}, map[string]string{"password-file": lines}, usage},
		{"damaged input", probeCut, "", "merge", []string{out, doc}, nil, own(client.CodeDamaged)},
		{"damaged encrypted input", `{"locked":true,"pdf":true,"encrypted":true,"repaired":true}`, "", "decrypt", []string{doc, out}, map[string]string{"password-file": word}, own(client.CodeDamaged)},
		{"broken data after exit 0", probeOK, `echo 'warning: ignoring zlib error: incorrect data check' >&2; echo x > "$out"`, "extract-text", []string{doc, out}, nil, own(client.CodeInputInvalid)},
		{"failed run on a bad image", probeImage, `echo 'format error: unknown image file format' >&2; exit 1`, "render-page", []string{doc, out}, nil, own(client.CodeInputInvalid)},
		{"cut JPEG after exit 0", probeImage, `echo 'warning: premature end of file in jpeg' >&2; echo x > "$out"`, "render-page", []string{doc, out}, nil, own(client.CodeInputInvalid)},
		{"damaged JPEG", probeImage, "", "render-page", []string{photo, out}, nil, own(client.CodeInputInvalid)},
		{"late repair", probeOK, `echo 'warning: repairing PDF document' >&2; echo x > "$out"`, "extract-text", []string{doc, out}, nil, own(client.CodeDamaged)},
		{"resolution zero", probeOK, "", "render-page", []string{doc, out}, map[string]string{"resolution": "0"}, usage},
		{"low scan resolution", probeOK, "", "read-scan", []string{doc, out}, map[string]string{"resolution": "71"}, usage},
		{"high scan resolution", probeOK, "", "read-scan", []string{doc, out}, map[string]string{"resolution": "1201"}, usage},
		{"garbage below the levels", probeOK, "", "clean", []string{doc, out}, map[string]string{"garbage": "-1"}, usage},
		{"garbage above the levels", probeOK, "", "clean", []string{doc, out}, map[string]string{"garbage": "5"}, usage},
		{"no column", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"columns": "0"}, usage},
		{"many columns", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"columns": "21"}, usage},
		{"no row", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"rows": "0"}, usage},
		{"many rows", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"rows": "21"}, usage},
		{"large poster margin", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"margin": "14401"}, usage},
		{"large trim margin", probeOK, "", "trim", []string{doc, out}, map[string]string{"margin": "14401"}, usage},
		{"small trim margin", probeOK, "", "trim", []string{doc, out}, map[string]string{"margin": "-14401"}, usage},
		{"broken object path", probeOK, "", "extract-stream", []string{doc, out}, map[string]string{"object": "a b"}, usage},
		{"no parent folder", probeOK, "", "clean", []string{doc, filepath.Join(dir, "no", "out.pdf")}, nil, usage},
		{"no empty signature field", probeOK, `printf 'Verifying signature 7:\n\tDistinguished name: cn=A\n'`, "sign", []string{doc, out}, map[string]string{"certificate": word, "password-file": word}, own(client.CodeSignatureMissing)},
		{"no signature to clear", probeOK, `printf 'Verifying signature 7:\n\tSignature is not signed.\n'`, "clear-signatures", []string{doc, out}, nil, own(client.CodeSignatureMissing)},
		{"page past the end", probeOK, "", "render-page", []string{doc, out}, map[string]string{"page": "3"}, own(client.CodePageOutOfRange)},
		{"range past the end", probeOK, "", "clean", []string{doc, out}, map[string]string{"pages": "1,2-3"}, own(client.CodePageOutOfRange)},
		{"broken range", probeOK, "", "clean", []string{doc, out}, map[string]string{"pages": "1-"}, usage},
		{"page zero", probeOK, "", "render-page", []string{doc, out}, map[string]string{"page": "0"}, usage},
		{"resolution over the limit", probeOK, "", "render-page", []string{doc, out}, map[string]string{"resolution": "1201"}, usage},
		{"margin that is no number", probeOK, "", "trim", []string{doc, out}, map[string]string{"margin": "NaN"}, usage},
		{"negative poster margin", probeOK, "", "split-poster", []string{doc, out}, map[string]string{"margin": "-1"}, usage},
		{"occupied output", probeOK, "", "clean", []string{doc, taken}, nil, own(contract.ConfirmationRequired)},
		{"output over the input", probeOK, "", "clean", []string{doc, doc}, map[string]string{"force": "true"}, usage},
		{"output over an alias", probeOK, "", "clean", []string{filepath.Join(dir, "alias.pdf"), doc}, map[string]string{"force": "true"}, usage},
		{"output over the password", probeLocked, "", "decrypt", []string{doc, word}, map[string]string{"password-file": word, "force": "true"}, usage},
		{"page pattern in the output", probeOK, "", "clean", []string{doc, filepath.Join(dir, "p%d.pdf")}, nil, usage},
		{"object without a resource", probeOK, `echo '{"kind":""}'`, "extract-resource", []string{doc, out}, map[string]string{"object": "3"}, own(client.CodeObjectNotFound)},
		{"object that is no stream", probeOK, `echo '1 0 obj <</A 1>>'`, "extract-stream", []string{doc, out}, map[string]string{"object": "1"}, own(client.CodeObjectNotFound)},
		{"no signature field", probeOK, `echo 'No signatures found!' >&2`, "sign", []string{doc, out}, map[string]string{"certificate": word, "password-file": word}, own(client.CodeSignatureMissing)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.want.Lead == client.CodePermissionDenied && os.Getuid() == 0 {
				t.Fatal("run this test as another user than root")
			}
			fakeTool(t, tc.probe, tc.body)
			protected := []string{doc, taken, comma, word, dash}
			providertest.Refuses(t, Provider, provider.Call{Path: "mupdftools " + tc.path, Args: tc.args, Flags: tc.flags, Printer: testPrinter(t)}, tc.want, protected...)
			if _, err := os.Lstat(out); err == nil {
				t.Fatal("a refusal wrote the output")
			}
		})
	}
}
