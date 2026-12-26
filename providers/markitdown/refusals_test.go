package markitdown

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/providers/markitdown/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRefusalsInBothModes(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("run this test as a user without root rights")
	}
	in := inputs(t)
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	locked := write(t, at("locked.csv"), "a,b\n")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	huge := write(t, at("huge.csv"), "")
	if err := os.Truncate(huge, 128<<20+1); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(in("in.csv"), at("link.csv")); err != nil {
		t.Fatal(err)
	}
	out := at("out.md")
	invalid, media, usage := client.CodeInvalidInput, client.CodeMediaInput, contract.UsageInvalid
	for _, tc := range []struct {
		name, path string
		args       []string
		flags      flags
		code       contract.Code
	}{
		{"absent", "convert", []string{at("absent.pdf"), out}, nil, client.CodeFileNotFound},
		{"missing parent", "convert", []string{at("gone/../in.csv"), out}, nil, client.CodeFileNotFound},
		{"unreadable", "convert", []string{locked, out}, nil, client.CodePermissionDenied},
		{"folder", "convert", []string{dir, out}, nil, usage},
		{"absent other type", "convert", []string{at("absent.txt"), out}, nil, client.CodeFileNotFound},
		{"other type", "convert", []string{in("notes.txt"), out}, nil, client.CodeUnsupportedFormat},
		{"image", "convert", []string{in("dot.png"), out}, nil, media},
		{"image named csv", "convert", []string{in("png-as.csv"), out}, nil, media},
		{"sound named pdf", "convert", []string{in("mp3-as.pdf"), out}, nil, media},
		{"image in a zip", "convert", []string{in("image.zip"), out}, nil, media},
		{"empty", "convert", []string{write(t, at("empty.csv"), ""), out}, nil, invalid},
		{"cut pdf", "convert", []string{in("cut.pdf"), out}, nil, invalid},
		{"cut message", "convert", []string{in("cut.msg"), out}, nil, invalid},
		{"workbook named msg", "convert", []string{in("xls-as.msg"), out}, nil, invalid},
		{"zip named docx", "convert", []string{in("zip-as.docx"), out}, nil, invalid},
		{"missing chapter", "convert", []string{in("hole.epub"), out}, nil, invalid},
		{"bad json", "convert", []string{in("bad.json"), out}, nil, invalid},
		{"bad xml", "convert", []string{write(t, at("bad.xml"), "<a><b>x</a>"), out}, nil, invalid},
		{"binary csv", "convert", []string{write(t, at("binary.csv"), "a\x00b"), out}, nil, invalid},
		{"locked office file", "convert", []string{in("locked.docx"), out}, nil, client.CodeProtected},
		{"over the limit", "convert", []string{huge, out}, nil, client.CodeLimitExceeded},
		{"web address", "convert", []string{" HTTPS://example.com/a.html", out}, nil, usage},
		{"data uri", "convert", []string{"data:text/csv,a", out}, nil, usage},
		{"same file", "convert", []string{in("in.csv"), at("link.csv")}, nil, usage},
		{"output in no folder", "convert", []string{in("in.csv"), at("gone/out.md")}, nil, usage},
		{"occupied output", "convert", []string{in("in.csv"), in("kept.md")}, nil, contract.ConfirmationRequired},
		{"empty stdin", "pipe", []string{"-", out}, nil, invalid},
		{"unknown extension", "pipe", []string{in("in.csv"), out}, flags{"extension": "png"}, usage},
		{"unknown type", "pipe", []string{in("in.csv"), out}, flags{"mime-type": "audio/mpeg"}, usage},
		{"hints that disagree", "pipe", []string{in("in.csv"), out}, flags{"extension": "csv", "mime-type": "text/html"}, usage},
		{"unknown charset", "pipe", []string{in("in.csv"), out}, flags{"charset": "nope"}, usage},
		{"charset of a document", "pipe", []string{in("in.docx"), out}, flags{"charset": "utf-8"}, usage},
		{"other charset", "pipe", []string{in("latin1.csv"), out}, flags{"extension": "csv", "charset": "utf-8"}, invalid},
		{"other ascii", "pipe", []string{in("latin1.csv"), out}, flags{"extension": "csv", "charset": "ascii"}, invalid},
		{"image stream", "pipe", []string{in("dot.png"), out}, nil, media},
		{"binary stream", "pipe", []string{at("binary.csv"), out}, nil, client.CodeUnsupportedFormat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, "exit 9\n")
			call := provider.Call{Path: "markitdown " + tc.path, Args: tc.args, Flags: tc.flags, Printer: printer(t)}
			providertest.Refuses(t, Provider, call, contract.Verdict{Lead: tc.code, Exit: contract.ExitUsage}, filepath.Dir(in("in.csv")))
			absent(t, out)
		})
	}
}

func TestMissingProgram(t *testing.T) {
	in := inputs(t)
	t.Setenv("PATH", t.TempDir())
	call := provider.Call{Path: "markitdown convert", Args: []string{in("in.csv"), in("out.md")}, Printer: printer(t)}
	providertest.Refuses(t, Provider, call, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, filepath.Dir(in("in.csv")))
}

func TestFailuresOfTheRun(t *testing.T) {
	in := inputs(t)
	attempt := "markitdown._exceptions.FileConversionException: File conversion failed after 1 attempts:\n - PdfConverter threw "
	for _, tc := range []struct {
		name, input, script string
		code                contract.Code
		exit                contract.ExitCode
	}{
		{"password", "locked.pdf", fails(attempt + "PDFPasswordIncorrect with message: "), client.CodeProtected, contract.ExitUsage},
		{"damage", "in.pdf", fails(attempt + "PDFSyntaxError with message: x"), client.CodeInvalidInput, contract.ExitUsage},
		{"no converter", "in.pdf", fails("markitdown._exceptions.UnsupportedFormatException: x"), client.CodeUnsupportedFormat, contract.ExitUsage},
		{"limit", "in.zip", fails("markitdown._exceptions.ArchiveLimitExceeded: x"), client.CodeLimitExceeded, contract.ExitUsage},
		{"missing extra", "in.pdf", fails(attempt + "MissingDependencyException with message: x"), contract.PrereqMissing, contract.ExitHuman},
		{"encrypted workbook", "in.xls", fails(attempt + "XLRDError with message: Workbook is encrypted"), client.CodeProtected, contract.ExitUsage},
		{"no memory", "in.pdf", fails(attempt + "MemoryError with message: "), contract.Runtime, contract.ExitRuntime},
		{"unknown", "in.pdf", fails("boom"), contract.Runtime, contract.ExitRuntime},
		{"no output file", "in.pdf", "exit 0\n", contract.Runtime, contract.ExitRuntime},
		{"empty file", "scan.pdf", ": > \"$out\"\n", client.CodeEmptyOutput, contract.ExitUsage},
		{"only spaces", "scan.pdf", "printf '\\n\\f\\n' > \"$out\"\n", client.CodeEmptyOutput, contract.ExitUsage},
		{"not utf-8", "in.pdf", "printf '\\377\\376x' > \"$out\"\n", contract.Runtime, contract.ExitRuntime},
		{"raw csv", "in.csv", "printf 'Name,Qty' > \"$out\"\n", client.CodeInvalidInput, contract.ExitUsage},
		{"file list of a document", "in.docx", "printf 'Content from the zip file `in.docx`:' > \"$out\"\n", contract.Runtime, contract.ExitRuntime},
		{"other shape", "in.xlsx", "printf 'x' > \"$out\"\n", contract.Runtime, contract.ExitRuntime},
		{"zip without a result", "in.zip", "printf 'Content from the zip file `in.zip`:' > \"$out\"\n", client.CodeEmptyOutput, contract.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake(t, tc.script)
			out := filepath.Join(t.TempDir(), "out.md")
			got := run(t, "convert", []string{in(tc.input), out}, nil)
			expect(t, got, tc.code, tc.exit)
			expect(t, run(t, "convert", []string{in(tc.input), out}, flags{"dry-run": "true"}), tc.code, tc.exit)
			if tc.code == contract.PrereqMissing && !slices.Contains(got.Errors[0].Next, "markitdown[all]") {
				t.Fatalf("no install command: %+v", got.Errors[0])
			}
			absent(t, out)
		})
	}
	t.Run("charset that only the tool refuses", func(t *testing.T) {
		fake(t, "echo 'Invalid charset: utf-8'\nexit 1\n")
		expect(t, run(t, "pipe", []string{in("in.csv"), in("out.md")}, flags{"charset": "utf-8"}), contract.UsageInvalid, contract.ExitUsage)
	})
}
