package weasyprint

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/providers/weasyprint/client"
	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func TestRender(t *testing.T) {
	tool(t, "")
	t.Setenv("TMPDIR", t.TempDir())
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)
	files := t.TempDir()
	input, note := writeFile(t, filepath.Join(files, "a.html"), "<p>"), writeFile(t, filepath.Join(files, "note.txt"), "note\n")
	for _, tc := range []struct {
		flags flags
		lists lists
		want  string
		key   string
		value any
	}{
		{nil, nil, "blank", "pages", 1},
		{nil, lists{"stylesheet": {note}}, "two", "pages", 2},
		{nil, lists{"attachment": {note}}, "attach", "attachments", 3},
		{flags{"pdf-forms": "true"}, nil, "form", "form_fields", 2},
		{flags{"pdf-tags": "true"}, nil, "tags", "tagged", true},
		{flags{"pdf-variant": "pdf/a-1b"}, nil, "a-1b", "variant", "pdf/a-1b"},
		{flags{"pdf-variant": "pdf/ua-2"}, nil, "ua-2", "tagged", true},
	} {
		dir := t.TempDir()
		output, dry := filepath.Join(dir, "x.pdf"), flags{"dry-run": "true"}
		for name, value := range tc.flags {
			dry[name] = value
		}
		v, data := run(t, newCall(t, dry, tc.lists, input, output))
		if v.Exit != 0 || data["overwrite"] != false || data[tc.key] != tc.value || names(t, dir) != "" {
			t.Errorf("dry run of %s: %+v %v", tc.want, v, data)
		}
		v, data = run(t, newCall(t, tc.flags, tc.lists, input, output))
		got, _ := os.ReadFile(output)
		want, err := os.ReadFile("client/testdata/" + tc.want + ".pdf.real")
		if err != nil || v.Exit != 0 || !bytes.Equal(got, want) || data["bytes_written"] != int64(len(want)) || data[tc.key] != tc.value {
			t.Fatalf("%s: %+v %v", tc.want, v, data)
		}
		if info, err := os.Stat(output); err != nil || info.Mode().Perm() != 0o600 || names(t, dir) != "x.pdf" {
			t.Errorf("%s: wrong mode or leftover files: %s", tc.want, names(t, dir))
		}
	}
	if left := names(t, os.Getenv("TMPDIR")); left != "" {
		t.Errorf("a dry run left %s", left)
	}
}

func TestAllowMissing(t *testing.T) {
	tool(t, `echo "ERROR: Failed to load image at 'a': gone" >&2
echo "ERROR: Failed to load image at 'http://a': ValueError: URI uses disallowed protocol: http://a" >&2; name=dropped`)
	dir := t.TempDir()
	input := writeFile(t, filepath.Join(dir, "a.html"), "<p>")
	v, data := run(t, newCall(t, flags{"allow-missing": "true", "pdf-variant": "pdf/a-1b"}, nil, input, filepath.Join(dir, "x.pdf")))
	if v.Exit != 0 || data["missing_resources"] != 2 || data["remote_resources"] != 1 {
		t.Errorf("%+v %v", v, data)
	}
}

func TestDamagedImageCountsOnce(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "l'a.png"), "\x89PNG\r\n\x1a\n")
	input := writeFile(t, filepath.Join(dir, "a.html"), `<img src="l'a.png?v=1">`)
	for _, log := range []string{"", `echo "ERROR: Failed to load image at \"file:///l'a.png?v=1\": " >&2`} {
		tool(t, log)
		v, data := run(t, newCall(t, flags{"allow-missing": "true", "dry-run": "true"}, nil, input, filepath.Join(dir, "x.pdf")))
		if v.Exit != 0 || data["missing_resources"] != 1 {
			t.Errorf("%q: %+v %v", log, v, data)
		}
	}
}

func TestPaths(t *testing.T) {
	tool(t, `[ -f "$2" ] || exit 8`)
	t.Chdir(t.TempDir())
	for _, dir := range []string{"-in", "http:", "real/deep"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("real/deep", "link"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ input, output, file string }{
		{"-in/a.html", "-x.pdf", "-x.pdf"}, {"http:/a.html", "link/../y.pdf", "real/y.pdf"}, {"link/../b.html", "a b.pdf", "a b.pdf"},
	} {
		writeFile(t, tc.input, "<p>")
		if v, _ := run(t, newCall(t, flags{"dry-run": "true"}, nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("dry run of %s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err == nil {
			t.Errorf("the dry run wrote %s", tc.file)
		}
		if v, _ := run(t, newCall(t, nil, nil, tc.input, tc.output)); v.Exit != 0 {
			t.Errorf("%s: %+v", tc.output, v)
		}
		if _, err := os.Stat(tc.file); err != nil {
			t.Error(err)
		}
	}
	missing := newCall(t, nil, nil, "-in/a.html", "none/../z.pdf")
	providertest.Refuses(t, Provider, missing, contract.Verdict{Lead: contract.UsageInvalid, Exit: contract.ExitUsage}, "real")
}

func TestCompetingWriter(t *testing.T) {
	dir := t.TempDir()
	input, output := writeFile(t, filepath.Join(t.TempDir(), "a.html"), "<p>"), filepath.Join(dir, "x.pdf")
	tool(t, `echo other > '`+output+`.new'; /bin/mv -f '`+output+`.new' '`+output+`'`)
	if v, _ := run(t, newCall(t, nil, nil, input, output)); v.Lead != contract.ConfirmationRequired || v.Exit != contract.ExitUsage {
		t.Errorf("new output: %+v", v)
	}
	if v, _ := run(t, newCall(t, flags{"force": "true"}, nil, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("replaced output: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\n" || names(t, dir) != "x.pdf" {
		t.Errorf("the other writer lost its file: %q", raw)
	}
	// This writer keeps the file, and changes only its text.
	tool(t, `echo more >> '`+output+`'`)
	if v, _ := run(t, newCall(t, flags{"force": "true", "dry-run": "true"}, nil, input, output)); v.Exit != 0 {
		t.Errorf("a dry run saves nothing, so it has no conflict: %+v", v)
	}
	if v, _ := run(t, newCall(t, flags{"force": "true"}, nil, input, output)); v.Lead != client.CodeOutputConflict || v.Exit != contract.ExitRuntime {
		t.Errorf("output changed in place: %+v", v)
	}
	if raw, _ := os.ReadFile(output); string(raw) != "other\nmore\nmore\n" || names(t, dir) != "x.pdf" {
		t.Errorf("the other writer lost its text: %q", raw)
	}
}

func TestCancel(t *testing.T) {
	for _, tc := range []struct {
		signal os.Signal
		want   contract.Verdict
	}{
		{syscall.SIGINT, contract.Verdict{Lead: contract.Interrupted, Exit: contract.ExitInterrupted}},
		{syscall.SIGTERM, contract.Verdict{Lead: contract.Terminated, Exit: contract.ExitTerminated}},
	} {
		dir, marker := t.TempDir(), filepath.Join(t.TempDir(), "started")
		output := writeFile(t, filepath.Join(dir, "x.pdf"), "old")
		tool(t, `: > '`+marker+`'; exec /bin/sleep 60`)
		call := newCall(t, flags{"force": "true"}, nil, writeFile(t, filepath.Join(dir, "a.html"), "<p>"), output)
		providertest.Cancels(t, registry(t), providertest.CancelCase{Marker: marker, Signal: tc.signal, Want: tc.want, Paths: []string{dir}}, func(ctx context.Context) contract.Outcome {
			return render(ctx, call)
		})
	}
}
