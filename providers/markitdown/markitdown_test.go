package markitdown

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/markitdown/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestEachFormat(t *testing.T) {
	in := inputs(t)
	for name, text := range map[string]string{
		"in.pdf": "Garden plan 2026", "in.docx": "# Garden plan", "in.pptx": "<!-- Slide number: 1 -->\n# Garden plan", "in.xlsx": "## Stock\n" + table,
		"in.xls": "## Stock\n" + table, "in.csv": table, "in.html": "# Garden plan", "in.epub": "# Beans", "in.msg": "# Email Message\n\n## Content",
		"in.json": `{"a": 1}`, "in.xml": "<a/>", "feed.xml": "# Garden news",
	} {
		t.Run(name, func(t *testing.T) {
			saved := fake(t, says(t, text))
			out := filepath.Join(t.TempDir(), "out.md")
			got := data(t, run(t, "convert", []string{in(name), out}, nil))
			if got["format"] != strings.TrimPrefix(filepath.Ext(name), ".") || got["bytes_written"] != int64(len(text)) || got["lines"] != strings.Count(text, "\n")+1 {
				t.Fatalf("got %+v", got)
			}
			if raw, err := os.ReadFile(out); err != nil || string(raw) != text {
				t.Fatalf("saved %q, %v", raw, err)
			}
			if args, _ := os.ReadFile(saved); !strings.HasSuffix(string(args), "\n--\n"+in(name)+"\n") {
				t.Fatalf("arguments: %q", args)
			}
		})
	}
}

func TestPipeSendsStdinAndHints(t *testing.T) {
	in := inputs(t)
	saved := fake(t, "/bin/cat > \"$out\"\n")
	out := in("out.md")
	call := provider.Call{
		Path: "markitdown pipe", Args: []string{"-", out}, JSON: true, Stdin: strings.NewReader(table), Printer: printer(t),
		Flags: flags{"extension": "CSV", "mime-type": "text/csv", "charset": "ISO-8859-1", "keep-data-uris": "true"},
	}
	if got := data(t, handle(t.Context(), call)); got["format"] != "csv" || got["keep_data_uris"] != true || got["input"] != "-" {
		t.Fatalf("got %+v", got)
	}
	args, _ := os.ReadFile(saved)
	if _, rest, _ := strings.Cut(string(args), "\n"); rest != "--extension=.csv\n--mime-type=text/csv\n--charset=latin1\n--keep-data-uris\n" {
		t.Fatalf("arguments: %q", args)
	}
	if raw, err := os.ReadFile(out); err != nil || string(raw) != table {
		t.Fatalf("saved %q, %v", raw, err)
	}
	call.Mode, call.Stdin = contract.Interactive, strings.NewReader(table)
	expect(t, handle(t.Context(), call), contract.UsageInvalid, contract.ExitUsage)
}

func TestToolStaysOffline(t *testing.T) {
	in := inputs(t)
	t.Setenv("EXIFTOOL_PATH", "/usr/bin/exiftool")
	t.Setenv("NO_PROXY", "*")
	fake(t, "printf '%s|%s|%s|%s' \"$EXIFTOOL_PATH\" \"$NO_PROXY\" \"$HTTPS_PROXY\" \"$https_proxy\" > \"$out\"\n")
	out := in("out.md")
	data(t, run(t, "convert", []string{in("in.html"), out}, nil))
	if raw, _ := os.ReadFile(out); string(raw) != "||http://127.0.0.1:9|http://127.0.0.1:9" {
		t.Fatalf("environment: %q", raw)
	}
}

func zipFile(t *testing.T, names ...string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, name := range names {
		w, err := z.CreateHeader(&zip.FileHeader{Name: name, NonUTF8: name[0] == 0x82})
		if err == nil {
			_, err = w.Write([]byte("a,b\n"))
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return write(t, filepath.Join(t.TempDir(), "x.zip"), b.String())
}

func TestZipNamesSkippedFiles(t *testing.T) {
	// The byte 0x82 is an é in the first code page of DOS.
	input := zipFile(t, "a.csv", "b.bin", "\x82.csv")
	fake(t, says(t, "Content from the zip file `x.zip`:\n\n## File: a.csv\n\nx\n\n## File: é.csv\n\nx"))
	var stdout bytes.Buffer
	call := provider.Call{Path: "markitdown convert", Args: []string{input, filepath.Join(t.TempDir(), "out.md")}, Stdout: &stdout, Printer: printer(t)}
	out := handle(t.Context(), call)
	got := data(t, out)
	if got["converted_files"] != 2 || got["skipped_files"] != 1 || !slices.Equal(got["skipped"].([]string), []string{"b.bin"}) {
		t.Fatalf("got %+v", got)
	}
	if len(out.Warnings) != 1 || out.Warnings[0].Code != client.WarnSkippedFiles || !strings.Contains(out.Warnings[0].Message, "skipped 1 file of") {
		t.Fatalf("warnings %+v", out.Warnings)
	}
	if text := stdout.String(); !strings.Contains(text, "Converted") || !strings.Contains(text, `Skipped: "b.bin"`) {
		t.Fatalf("stdout %q", text)
	}
}

func TestPlainTextWarning(t *testing.T) {
	in := inputs(t)
	fake(t, says(t, "deep")+"echo 'UserWarning: (RecursionError). Falling back to plain-text extraction.' >&2\n")
	out := run(t, "convert", []string{in("in.html"), in("out.md")}, nil)
	data(t, out)
	if len(out.Warnings) != 1 || out.Warnings[0].Code != client.WarnPlainText {
		t.Fatalf("warnings %+v", out.Warnings)
	}
}

func TestReplaceNeedsForce(t *testing.T) {
	in := inputs(t)
	fake(t, says(t, table))
	args := []string{in("in.csv"), in("kept.md")}
	if got := data(t, run(t, "convert", args, flags{"force": "true", "dry-run": "true"})); got["overwrite"] != true || got["pending_checks"].([]provider.PendingCheck)[0].ID != "publication.rename" {
		t.Fatalf("dry run %+v", got)
	}
	if raw, _ := os.ReadFile(args[1]); string(raw) != "kept\n" {
		t.Fatalf("the dry run changed the output: %q", raw)
	}
	data(t, run(t, "convert", args, flags{"force": "true"}))
	if raw, _ := os.ReadFile(args[1]); string(raw) != table {
		t.Fatalf("saved %q", raw)
	}
}

func TestOutputThatChanges(t *testing.T) {
	in := inputs(t)
	kept := in("kept.md")
	fake(t, says(t, table)+"echo other >> '"+kept+"'\n")
	expect(t, run(t, "convert", []string{in("in.csv"), kept}, flags{"force": "true"}), client.CodeOutputConflict, contract.ExitRuntime)
	fake(t, says(t, table)+"echo other > '"+in("late.md")+"'\n")
	expect(t, run(t, "convert", []string{in("in.csv"), in("late.md")}, nil), contract.ConfirmationRequired, contract.ExitUsage)
	if raw, _ := os.ReadFile(in("late.md")); string(raw) != "other\n" {
		t.Fatalf("the other writer lost its file: %q", raw)
	}
}

func TestDashNamesAndDryRunText(t *testing.T) {
	in := inputs(t)
	t.Chdir(filepath.Dir(in("in.csv")))
	write(t, "-in.csv", "a,b\n")
	saved := fake(t, says(t, table))
	var stdout bytes.Buffer
	call := provider.Call{Path: "markitdown convert", Args: []string{"-in.csv", "-out.md"}, Flags: flags{"dry-run": "true"}, Stdout: &stdout, Printer: printer(t)}
	data(t, handle(t.Context(), call))
	absent(t, "-out.md")
	if _, err := os.Stat(saved); err != nil {
		t.Fatal("the dry run did not convert the file")
	}
	if !strings.Contains(stdout.String(), "Planned conversion") {
		t.Fatalf("stdout %q", stdout.String())
	}
	data(t, run(t, "convert", call.Args, nil))
	if args, _ := os.ReadFile(saved); !strings.HasSuffix(string(args), "\n--\n./-in.csv\n") {
		t.Fatalf("arguments: %q", args)
	}
}

func TestCancellation(t *testing.T) {
	in := inputs(t)
	marker := filepath.Join(t.TempDir(), "started")
	fake(t, ": > '"+marker+"'\nexec /bin/sleep 10\n")
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		_ = os.Remove(marker)
		p := printer(t)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{filepath.Dir(in("in.csv"))}}, func(ctx context.Context) contract.Outcome {
			return handle(ctx, provider.Call{Path: "markitdown convert", Args: []string{in("in.csv"), in("out.md")}, JSON: true, Printer: p})
		})
	}
}
