package qpdf

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLiveFailures proves that each failure path answers its one code and
// its exit, from the real qpdf.
func TestLiveFailures(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	write := func(name, text string, mode os.FileMode) string {
		if err := os.WriteFile(out(name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
		return out(name)
	}
	pw, opw := passwordFiles(t, dir)
	bad := write("bad.json", "nope", 0o600)
	write("data-11", "kept", 0o600)
	full := out("full")
	if err := os.Mkdir(full, 0o755); err != nil {
		t.Fatal(err)
	}
	write("full/kept.pdf", "kept", 0o600)
	locked := write("locked.pdf", read(t, f["plain.pdf"]), 0o000)
	ok(t, dir, "attachment", "add", f["plain.pdf"], f["note.txt"], "--id", "note", "-o", out("att.pdf"))
	ok(t, dir, "encryption", "add", out("att.pdf"), "-o", out("enc.pdf"), "--bits", "256", "--user-password-file", pw, "--owner-password-file", opw)
	cases := []struct {
		name string
		args []string
		exit int
		code string
	}{
		{"not a PDF", []string{"check", f["notpdf.pdf"]}, 1, "QPDF_PDF_UNREADABLE"},
		{"status of a file that is not a PDF, which qpdf answers with the exit of no encryption", []string{"encryption", "status", f["notpdf.pdf"]}, 1, "QPDF_PDF_UNREADABLE"},
		{"password of a file that is not a PDF", []string{"password", "check", f["notpdf.pdf"]}, 1, "QPDF_PDF_UNREADABLE"},
		{"a password file that does not exist", []string{"pages", "count", out("enc.pdf"), "--password-file", opw + "-missing"}, 2, "USAGE_INVALID"},
		{"a wrong password", []string{"pages", "count", out("enc.pdf"), "--password-file", out("bad.json")}, 2, "QPDF_PASSWORD_INVALID"},
		{"no password for the attachments of another PDF", []string{"attachment", "copy", f["other.pdf"], "--from", out("enc.pdf"), "-o", out("copy.pdf")}, 2, "QPDF_PASSWORD_INVALID"},
		{"a file that qpdf cannot open", []string{"pages", "count", locked}, 2, "QPDF_OPEN_FAILED"},
		{"a page that the file lacks", []string{"pages", "select", f["plain.pdf"], "--range", "9", "-o", out("range.pdf")}, 2, "QPDF_RANGE_INVALID"},
		{"an angle that is no multiple of 90", []string{"pages", "rotate", f["plain.pdf"], "--angle", "45", "-o", out("angle.pdf")}, 2, "QPDF_RANGE_INVALID"},
		{"an attachment to extract that the file lacks", []string{"attachment", "extract", out("att.pdf"), "nope", "-o", out("nope.txt")}, 2, "QPDF_ATTACHMENT_NOT_FOUND"},
		{"an attachment to remove that the file lacks", []string{"attachment", "remove", out("att.pdf"), "nope", "-o", out("nope.pdf")}, 2, "QPDF_ATTACHMENT_NOT_FOUND"},
		{"an attachment key that exists", []string{"attachment", "add", out("att.pdf"), f["note.txt"], "--id", "note", "-o", out("twice.pdf")}, 2, "QPDF_ATTACHMENT_EXISTS"},
		{"a date that is no PDF date", []string{"attachment", "add", f["plain.pdf"], f["note.txt"], "--created", "yesterday", "-o", out("date.pdf")}, 2, "QPDF_DATE_INVALID"},
		{"40 bits without --allow-weak-crypto", []string{"encryption", "add", f["plain.pdf"], "--bits", "40", "-o", out("weak.pdf")}, 2, "QPDF_WEAK_CRYPTO"},
		{"a user password without an owner password", []string{"encryption", "add", f["plain.pdf"], "--bits", "256", "--user-password-file", pw, "-o", out("insecure.pdf")}, 2, "QPDF_INSECURE_PASSWORDS"},
		{"labels that do not start at page 1", []string{"labels", "set", f["plain.pdf"], "2:D", "-o", out("labels.pdf")}, 2, "QPDF_LABELS_INVALID"},
		{"a file that is no JSON to import", []string{"json", "import", bad, "-o", out("import.pdf")}, 2, "QPDF_JSON_INVALID"},
		{"a file that is no JSON to update from", []string{"json", "update", f["plain.pdf"], "--from", bad, "-o", out("update.pdf")}, 2, "QPDF_JSON_INVALID"},
		{"an input that does not exist", []string{"pages", "count", out("missing.pdf")}, 2, "USAGE_INVALID"},
		{"a version that is no PDF version", []string{"rewrite", f["plain.pdf"], "--force-version", "x", "-o", out("version.pdf")}, 2, "USAGE_INVALID"},
		{"no file and no --empty", []string{"pages", "select", "-o", out("none.pdf")}, 2, "USAGE_INVALID"},
		{"a range count that differs from the file count", []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "--range", "1", "-o", out("count.pdf")}, 2, "USAGE_INVALID"},
		{"an output whose folder does not exist", []string{"rewrite", f["plain.pdf"], "-o", out("nowhere/out.pdf")}, 2, "USAGE_INVALID"},
		{"an output that is the input", []string{"rewrite", f["plain.pdf"], "-o", f["plain.pdf"]}, 2, "USAGE_INVALID"},
		{"an output that exists, without --force", []string{"rewrite", f["plain.pdf"], "-o", f["other.pdf"]}, 2, "CONFIRMATION_REQUIRED"},
		{"a split into a folder that holds files, without --force", []string{"pages", "split", f["plain.pdf"], "-o", full}, 2, "CONFIRMATION_REQUIRED"},
		{"stream files that exist, without --force", []string{"json", "export", f["plain.pdf"], "--streams", "file", "--stream-prefix", out("data"), "-o", out("streams.json")}, 2, "CONFIRMATION_REQUIRED"},
		{"a first pass file that exists, without --force", []string{"rewrite", f["plain.pdf"], "--linearize", "--linearize-pass1", f["note.txt"], "-o", out("lin.pdf")}, 2, "CONFIRMATION_REQUIRED"},
		{"a label spec that is an argument file", []string{"labels", "set", f["plain.pdf"], "@spec", "-o", out("at.pdf")}, 2, "USAGE_INVALID"},
		{"a label spec that ends the specs", []string{"labels", "set", f["plain.pdf"], "-o", out("dash.pdf"), "--", "1:r", "--", "--qdf"}, 2, "USAGE_INVALID"},
		{"a split of 0 pages per file", []string{"pages", "split", f["plain.pdf"], "--size", "0", "-o", out("zero")}, 2, "USAGE_INVALID"},
		{"a negative bound", []string{"images", "optimize", f["image.pdf"], "--min-width=-1", "-o", out("negative.pdf")}, 2, "USAGE_INVALID"},
		{"attachments to copy whose key exists", []string{"attachment", "copy", out("att.pdf"), "--from", out("att.pdf"), "-o", out("conflict.pdf")}, 2, "QPDF_ATTACHMENT_EXISTS"},
		{"the dry run of an output that exists, without --force", []string{"rewrite", f["plain.pdf"], "-o", f["other.pdf"], "--dry-run"}, 2, "CONFIRMATION_REQUIRED"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { fails(t, ncly(t, dir, c.args...), c.exit, c.code) })
	}
	t.Run("a file whose name starts with @", func(t *testing.T) {
		// qpdf reads a word that starts with @ as an argument file, so the
		// client must keep such a name a path.
		write("@plain.pdf", read(t, f["plain.pdf"]), 0o600)
		equal(t, ok(t, dir, "pages", "count", "@plain.pdf"), 3, "pages")
	})
	t.Run("a damaged file warns", func(t *testing.T) {
		r := ok(t, dir, "rewrite", f["damaged.pdf"], "-o", out("repaired.pdf"))
		equal(t, r, "QPDF_WARNING", "warnings", 0, "code")
	})
	if read(t, f["other.pdf"]) != read(t, filepath.Join(dir, "other.pdf")) {
		t.Fatal("a refused write changed its output")
	}
}

// TestLivePrereq proves that a machine without qpdf answers PREREQ_MISSING
// with exit 78, for a read and for the dry run of a write.
func TestLivePrereq(t *testing.T) {
	dir, f := liveDir(t)
	host, err := exec.LookPath("ncly")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"pages", "count", f["plain.pdf"]}, {"rewrite", f["plain.pdf"], "-o", filepath.Join(dir, "x.pdf"), "--dry-run"}} {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		cmd := exec.CommandContext(ctx, host, append([]string{"qpdf"}, args...)...)
		cmd.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + t.TempDir(), "NCLY_JSON=1", "NCLY_NO_INPUT=1"}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		cancel()
		var r result
		lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
		_ = json.Unmarshal([]byte(lines[len(lines)-1]), &r.data)
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			r.exit = exit.ExitCode()
		}
		fails(t, r, 78, "PREREQ_MISSING")
	}
}

// TestLiveDrift proves the compensation of the gap no-machine-output. A
// qpdf whose text drifts from the shape of the intake gives RUNTIME with
// exit 1, never a success, and a split publishes no file. A fake qpdf first
// in PATH prints that text.
func TestLiveDrift(t *testing.T) {
	dir, f := liveDir(t)
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := `#!/bin/sh
for a; do last=$a; done
case " $* " in
*" --version "*) echo 'qpdf version 12.4.2' ;;
*" --split-pages "*) page=$(echo "$last" | sed 's/%d/1/'); : > "$page"; echo "qpdf: created $page" ;;
*" --progress "*) : > "$last"; echo "qpdf: $last: write progress: 100%"; echo 'strange line' ;;
*" --check "*) printf 'PDF Version: 1.7\nFile is not encrypted\nFile is not linearized\nstrange line\n' ;;
*" --report-memory-usage "*) : > "$last" ;;
*" --list-attachments "*) echo 'note -> 11,0'; echo '  strange: line' ;;
*) echo 'three pages' ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "qpdf"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	parts := filepath.Join(dir, "parts")
	for _, args := range [][]string{
		{"pages", "count", f["plain.pdf"]},
		{"check", f["plain.pdf"]},
		{"pages", "split", f["plain.pdf"], "-o", parts},
		{"rewrite", f["plain.pdf"], "--progress", "-o", filepath.Join(dir, "progress.pdf")},
		{"rewrite", f["plain.pdf"], "--report-memory", "-o", filepath.Join(dir, "memory.pdf")},
		{"attachment", "list", f["plain.pdf"], "--details"},
	} {
		fails(t, ncly(t, dir, args...), 1, "RUNTIME")
	}
	if entries, _ := os.ReadDir(parts); len(entries) != 0 {
		t.Fatalf("a drifted split published %d files", len(entries))
	}
}
