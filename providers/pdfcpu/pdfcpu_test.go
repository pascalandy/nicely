package pdfcpu

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestProviderCheck(t *testing.T) {
	if err := provider.Check(Provider); err != nil {
		t.Fatal(err)
	}
}

func TestWrites(t *testing.T) {
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	tool(t, "")
	dir := t.TempDir()
	in := put(t, filepath.Join(dir, "in.pdf"), sample)
	if err := os.Chmod(in, 0o644); err != nil { //nolint:gosec // The output must not copy this mode.
		t.Fatal(err)
	}
	out, folder := filepath.Join(dir, "out.pdf"), filepath.Join(dir, "parts")
	for _, dry := range []string{"true", "false"} {
		for path, target := range map[string]string{"optimize": out, "split": folder} {
			var text bytes.Buffer
			got := outcome(t, provider.Call{Path: "pdfcpu " + path, Args: []string{in, target}, Flags: flags{"dry-run": dry}, Stdout: &text})
			if len(got.Errors) > 0 || text.Len() == 0 {
				t.Fatalf("%s: %+v, text %q", path, got, text.String())
			}
			_, err := os.Stat(target)
			if exists := err == nil; exists != (dry == "false") {
				t.Errorf("%s with dry run %s: exists %v", path, dry, exists)
			}
			data, _ := got.Data.(fields)
			if _, pending := data["pending_checks"]; pending != (dry == "true") {
				t.Errorf("%s with dry run %s: pending %v", path, dry, pending)
			}
		}
	}
	for path, mode := range map[string]os.FileMode{out: 0o600, folder: 0o700, filepath.Join(folder, "x_1.pdf"): 0o600} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", path, info, err)
		}
	}
	put(t, out, "old")
	got := outcome(t, provider.Call{Path: "pdfcpu optimize", Args: []string{in, out}, Flags: flags{"force": "true"}, JSON: true})
	if data, err := os.ReadFile(out); len(got.Errors) > 0 || err != nil || string(data) != sample[:10]+" \n%%EOF\n" {
		t.Errorf("replace: %+v %q %v", got, data, err)
	}
	left, err := filepath.Glob(filepath.Join(os.Getenv("TMPDIR"), "*"))
	if err != nil || len(left) != 0 {
		t.Errorf("private folders stay: %v", left)
	}
}

func TestNamesThatThePDFToolReads(t *testing.T) {
	tool(t, `case "$out" in *'*'*) echo 'expanded a star' >&2; exit 1;; esac`)
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.MkdirAll("real/deep", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"-dash.pdf", "a * b.pdf", "plain", "real/up.pdf"} {
		put(t, name, sample)
	}
	for in, out := range map[string]string{"-dash.pdf": "-out.pdf", "a * b.pdf": "star.pdf", "plain": "text", "link/../up.pdf": "link/../new.pdf"} {
		if got := outcome(t, provider.Call{Path: "pdfcpu optimize", Args: []string{in, out}, JSON: true}); len(got.Errors) > 0 {
			t.Errorf("%s: %+v", in, got)
		}
		if _, err := os.Stat(out); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat("real/new.pdf"); err != nil {
		t.Error(err)
	}
}
