package ghostscript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/providers/ghostscript/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsBothModes(t *testing.T) {
	installFakeGS(t, `exit 1`)
	dir := t.TempDir()
	doc := pdfInput(t, dir)
	notDoc := filepath.Join(dir, "plain.pdf")
	writeFile(t, notDoc, []byte("not a document\n"))
	occupiedPNG := filepath.Join(dir, "existing.png")
	writeFile(t, occupiedPNG, []byte("kept"))
	occupiedPDF := filepath.Join(dir, "existing.pdf")
	writeFile(t, occupiedPDF, []byte("kept"))
	occupiedTXT := filepath.Join(dir, "existing.txt")
	writeFile(t, occupiedTXT, []byte("kept"))
	sub := filepath.Join(dir, "subdir")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.png")
	printer := testPrinter(t)

	for _, tc := range []struct {
		name string
		call provider.Call
		want contract.Verdict
	}{
		{
			name: "missing input",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{filepath.Join(dir, "nope.pdf"), out}, Printer: printer},
			want: contract.Verdict{Lead: client.CodeFileNotFound, Exit: contract.ExitUsage},
		},
		{
			name: "input that is neither PDF nor PostScript",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{notDoc, out}, Printer: printer},
			want: contract.Verdict{Lead: client.CodeInputInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "directory input",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{sub, out}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "occupied output without force",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, occupiedPNG}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "same input and output",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, doc}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "page zero",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, out}, Flags: map[string]string{"page": "0"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "resolution above the maximum",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, out}, Flags: map[string]string{"resolution": "1201"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "unknown image format",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, out}, Flags: map[string]string{"format": "gif"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "percent sign in the output name",
			call: provider.Call{Path: "ghostscript render-page", Args: []string{doc, filepath.Join(dir, "page-%d.png")}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "unknown PDF preset",
			call: provider.Call{Path: "ghostscript rewrite-pdf", Args: []string{doc, filepath.Join(dir, "out.pdf")}, Flags: map[string]string{"settings": "minimal"}, Printer: printer},
			want: contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage},
		},
		{
			name: "rewrite with occupied output",
			call: provider.Call{Path: "ghostscript rewrite-pdf", Args: []string{doc, occupiedPDF}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
		{
			name: "extract with occupied output",
			call: provider.Call{Path: "ghostscript extract-text", Args: []string{doc, occupiedTXT}, Printer: printer},
			want: contract.Verdict{Lead: contract.ConfirmationRequired, Exit: contract.ExitUsage},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			providertest.Refuses(t, Provider, tc.call, tc.want, dir)
		})
	}
}

func TestMissingPrereqBothModes(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	doc := pdfInput(t, dir)
	call := provider.Call{
		Path:    "ghostscript render-page",
		Args:    []string{doc, filepath.Join(dir, "out.png")},
		Printer: testPrinter(t),
	}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, dir)
}
