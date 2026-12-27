package ocrmypdf

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/i18n"
	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestProvider(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (provider.Call, string) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "scan.pdf")
	if err := os.WriteFile(in, []byte("scan"), 0o600); err != nil {
		t.Fatal(err)
	}
	sub, err := fs.Sub(locales, "locales")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := i18n.Load(i18n.Locales(), sub)
	if err != nil {
		t.Fatal(err)
	}
	return provider.Call{Path: "ocrmypdf process", Args: []string{in, filepath.Join(dir, "out.pdf")}, Flags: map[string]string{}, Printer: bundle.Printer("en"), JSON: true}, dir
}

func tools(t *testing.T, script, missing string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for name, v := range map[string]string{"ocrmypdf": "17.16.0", "tesseract": "5.5.6", "gs": "10.08.1", "unpaper": "7.0.0", "pngquant": "3.0.3"} {
		if name == missing {
			continue
		}
		body := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo " + v + "; exit 0; fi\n" + script
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRefusals(t *testing.T) {
	c, dir := fixture(t)
	usage := contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}
	for _, flags := range []map[string]string{{"pages": "3-1"}, {"image-dpi": "0"}, {"sidecar": c.Args[1]}, {"language": "../eng"}, {"mode": "strip", "sidecar": "text.txt"}} {
		c.Flags = flags
		providertest.Refuses(t, Provider, c, usage, dir)
	}
	c.Flags = nil
	for _, name := range []string{"ocrmypdf", "gs", "tesseract", "unpaper", "pngquant"} {
		tools(t, "exit 1", name)
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.PrereqMissing, Exit: 78}, dir)
	}
	for _, script := range []string{"exit 99", "for last; do :; done; echo %PDF- > \"$last\""} {
		tools(t, script, "")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.Runtime, Exit: 1}, dir)
	}
	tools(t, "echo UnsupportedImageFormatError >&2; exit 2", "")
	providertest.Refuses(t, Provider, c, usage, dir)
	if err := os.WriteFile(c.Args[1], []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
}

func TestPublication(t *testing.T) {
	c, _ := fixture(t)
	var out bytes.Buffer
	c.JSON = false
	c.Stdout = &out
	tools(t, "for last; do :; done; printf '%s\\n' '%PDF-1.7' xref startxref 9 '%%EOF' > \"$last\"", "")
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		result := process(t.Context(), c)
		if len(result.Errors) > 0 || out.Len() == 0 {
			t.Fatal(result, out.String())
		}
		out.Reset()
		_, err := os.Stat(c.Args[1])
		if (err == nil) != (dry == "false") {
			t.Fatal(err)
		}
	}
}

func TestCancels(t *testing.T) {
	m, err := contract.ParseManifest(manifest, "")
	if err != nil {
		t.Fatal(err)
	}
	for sig, want := range map[syscall.Signal]contract.Verdict{
		syscall.SIGINT:  {Lead: contract.Interrupted, Exit: contract.ExitInterrupted},
		syscall.SIGTERM: {Lead: contract.Terminated, Exit: contract.ExitTerminated},
	} {
		c, dir := fixture(t)
		marker := filepath.Join(t.TempDir(), "started")
		tools(t, ": > '"+marker+"'\nexec /bin/sleep 10", "")
		providertest.Cancels(t, m.Registry(), providertest.CancelCase{Marker: marker, Signal: sig, Want: want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome { return process(ctx, c) })
	}
}

func TestDiagnostics(t *testing.T) {
	c, dir := fixture(t)
	for _, message := range []string{"InputFileError", "DpiError", "EncryptedPdfError", "DigitalSignatureError", "OSError: image file is truncated", "BadArgsError: --pages refers to page(s) 5"} {
		tools(t, "echo '"+message+"' >&2; exit 2", "")
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
}

const blankScript = `
for arg; do
 if [ "$prev" = --sidecar ]; then : > "$arg"; fi
 prev=$arg
done
printf '%s\n' '%PDF-1.7' xref startxref 9 '%%EOF' > "$prev"
`

func TestEmptySidecar(t *testing.T) {
	c, dir := fixture(t)
	tools(t, blankScript, "")
	side := filepath.Join(dir, "words.txt")
	c.Flags["sidecar"] = side
	if err := os.WriteFile(side, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(side, 0o640); err != nil {
		t.Fatal(err)
	}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.ConfirmationRequired, Exit: 2}, dir)
	c.Flags["force"] = "true"
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		result := process(t.Context(), c)
		if len(result.Errors) != 0 || result.Data.(map[string]any)["text_bytes"] != 0 {
			t.Fatal(result)
		}
		info, err := os.Stat(side)
		if err != nil || info.Mode().Perm() != 0o640 || info.Size() != map[string]int64{"true": 4, "false": 0}[dry] {
			t.Fatal(info, err)
		}
	}
}

func TestPathsAndPermissions(t *testing.T) {
	c, dir := fixture(t)
	tools(t, blankScript, "")
	t.Chdir(dir)
	if err := os.MkdirAll("actual/child", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("actual/child", "link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(c.Args[0], "-scan.pdf"); err != nil {
		t.Fatal(err)
	}
	c.Args = []string{"-scan.pdf", "missing/../out.pdf"}
	providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	c.Args[1] = "link/../out.pdf"
	c.Flags["sidecar"] = "-words.txt"
	defer syscall.Umask(syscall.Umask(0o077))
	for _, dry := range []string{"true", "false"} {
		c.Flags["dry-run"] = dry
		result := process(t.Context(), c)
		if len(result.Errors) != 0 {
			t.Fatal(result)
		}
		for _, name := range []string{"actual/out.pdf", "-words.txt"} {
			info, err := os.Stat(name)
			if dry == "true" && os.IsNotExist(err) {
				continue
			}
			if dry == "true" || err != nil || info.Mode().Perm() != 0o600 {
				t.Fatal(name, info, err)
			}
		}
	}
}

func TestRepairableInputs(t *testing.T) {
	c, dir := fixture(t)
	tools(t, blankScript, "")
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	pic := buf.Bytes()
	badCRC := bytes.Clone(pic)
	badCRC[len(pic)-1] ^= 1
	pdf := []byte("%PDF-1.7\nxref\nstartxref\n9\n%%EOF\n")
	c.Flags["sidecar"] = filepath.Join(dir, "words.txt")
	for _, data := range [][]byte{pdf[:len(pdf)-15], append(bytes.Clone(pdf), 'x'), pic[:len(pic)-10], badCRC} {
		if err := os.WriteFile(c.Args[0], data, 0o600); err != nil {
			t.Fatal(err)
		}
		providertest.Refuses(t, Provider, c, contract.Verdict{Lead: contract.UsageInvalid, Exit: 2}, dir)
	}
	for _, data := range [][]byte{pdf, pic} {
		if err := os.WriteFile(c.Args[0], data, 0o600); err != nil {
			t.Fatal(err)
		}
		c.Flags["dry-run"] = "true"
		if result := process(t.Context(), c); len(result.Errors) > 0 {
			t.Fatal(result)
		}
	}
}

func TestWriterDuringOCR(t *testing.T) {
	c, d := fixture(t)
	path := d + "/side.txt"
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	c.Flags["force"] = "true"
	c.Flags["sidecar"] = path
	tools(t, `echo competing > "`+path+`"`+blankScript, "")
	if out := process(t.Context(), c); len(out.Errors) == 0 {
		t.Fatal("accepted competing edit")
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "competing\n" {
		t.Fatal(string(b), e)
	}
	if _, e := os.Stat(c.Args[1]); !os.IsNotExist(e) {
		t.Fatal("published primary", e)
	}
}
