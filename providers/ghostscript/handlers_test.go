package ghostscript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/ghostscript/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

// TestDiagnosticsMapToOwnCodes runs each handler against a fake gs that prints one diagnostic, and checks
// the code and exit of the verdict. A refused run must publish nothing.
func TestDiagnosticsMapToOwnCodes(t *testing.T) {
	reg := registry(t)
	printer := testPrinter(t)
	dir := t.TempDir()
	doc := pdfInput(t, dir)

	for _, tc := range []struct {
		name string
		body string
		call provider.Call
		want contract.Verdict
	}{
		{
			name: "page past the last page gives a page code after exit 0",
			body: `echo "Requested FirstPage is greater than the number of pages in the file: 2"
exit 0`,
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "p.png")}, Flags: map[string]string{"page": "5"}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodePageOutOfRange, Exit: contract.ExitUsage},
		},
		{
			name: "corrupt cross-reference gives an input code after exit 0",
			body: `echo "   **** Error: Couldn't initialise file."
exit 0`,
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "c.png")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "invalid PostScript file access gives an input code",
			body: `echo "Error: /invalidfileaccess in --file--"
exit 1`,
			call: provider.Call{Path: "ghostscript validate-document", Args: []string{doc}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "unwritable output gives an output code after exit 0",
			body: `echo "GPL Ghostscript 10.08.0: **** Could not open the file '/x.png'." >&2
exit 0`,
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "u.png")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeOutputUnwritable, Exit: contract.ExitUsage},
		},
		{
			name: "unmatched page drawing error gives RUNTIME",
			body: `echo "   **** Error: Page drawing error occurred."
exit 0`,
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "d.png")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime},
		},
		{
			name: "exit 1 without a diagnostic gives RUNTIME",
			body: `exit 1`,
			call: provider.Call{Path: "ghostscript rewrite-pdf", Args: []string{doc, filepath.Join(dir, "r.pdf")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime},
		},
		{
			name: "exit 0 with no output file gives OUTPUT_INVALID",
			body: `exit 0`,
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "n.png")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeOutputInvalid, Exit: contract.ExitRuntime},
		},
		{
			name: "truncated image gives OUTPUT_INVALID and publishes nothing",
			body: outputPicker + `printf 'garbage' > "$out"
exit 0`,
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "t.png")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeOutputInvalid, Exit: contract.ExitRuntime},
		},
		{
			name: "PDF without its trailer gives OUTPUT_INVALID",
			body: outputPicker + `printf '%%PDF-1.4\n' > "$out"
exit 0`,
			call: provider.Call{Path: "ghostscript rewrite-pdf", Args: []string{doc, filepath.Join(dir, "t.pdf")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeOutputInvalid, Exit: contract.ExitRuntime},
		},
		{
			name: "PDF with zero startxref gives OUTPUT_INVALID",
			body: outputPicker + `printf '%%PDF-1.4\nstartxref\n0\n%%%%EOF\n' > "$out"
exit 0`,
			call: provider.Call{Path: "ghostscript rewrite-pdf", Args: []string{doc, filepath.Join(dir, "z.pdf")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeOutputInvalid, Exit: contract.ExitRuntime},
		},
		{
			name: "partial text without CRLF gives OUTPUT_INVALID",
			body: outputPicker + `printf 'par' > "$out"
exit 0`,
			call: provider.Call{Path: "ghostscript extract-text", Args: []string{doc, filepath.Join(dir, "par.txt")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeOutputInvalid, Exit: contract.ExitRuntime},
		},
		{
			name: "text run with no text gives EMPTY_OUTPUT",
			body: `exit 0`,
			call: provider.Call{Path: "ghostscript extract-text", Args: []string{doc, filepath.Join(dir, "e.txt")}, JSON: true, Printer: printer},
			want: contract.Verdict{Lead: client.CodeEmptyOutput, Exit: contract.ExitUsage},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installFakeGS(t, tc.body)
			got := run(t, tc.call)
			if v := reg.Decide(got); v.Lead != tc.want.Lead || v.Exit != tc.want.Exit {
				t.Fatalf("verdict = %+v, want %+v (outcome %+v)", v, tc.want, got.Errors)
			}
			for _, name := range []string{"p.png", "c.png", "u.png", "d.png", "r.pdf", "n.png", "t.png", "t.pdf", "z.pdf", "par.txt", "e.txt"} {
				if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
					t.Fatalf("%s was published after a refusal", name)
				}
			}
		})
	}
}

func TestRenderPublishesVerifiedPNG(t *testing.T) {
	dir := t.TempDir()
	doc := pdfInput(t, dir)
	fixture := filepath.Join(dir, "fixture.png")
	writeFile(t, fixture, pngBytes(t, 3, 2))
	installFakeGS(t, outputPicker+`/bin/cat "`+fixture+`" > "$out"
exit 0`)
	out := filepath.Join(dir, "page.png")
	got := run(t, provider.Call{Path: "ghostscript render-page", Args: []string{doc, out}, JSON: true, Printer: testPrinter(t)})
	if len(got.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", got.Errors)
	}
	data := dataOf(t, got)
	if data["width"] != 3 || data["height"] != 2 {
		t.Fatalf("page size = %v x %v, want 3 x 2", data["width"], data["height"])
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output was not published: %v", err)
	}
}

func TestValidateReportsCleanRunAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	doc := pdfInput(t, dir)
	installFakeGS(t, `exit 0`)
	got := run(t, provider.Call{Path: "ghostscript validate-document", Args: []string{doc}, JSON: true, Printer: testPrinter(t)})
	if len(got.Errors) != 0 || dataOf(t, got)["valid"] != true {
		t.Fatalf("validate outcome = %+v", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("validate wrote files: %v", entries)
	}
}
