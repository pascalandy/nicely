package qpdf

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLiveStagedWriteModeAndSymlink(t *testing.T) {
	r := newLiveRun(t)
	pdf, output := r.pdf(t), r.path("mode.pdf")
	control := r.path("mode-control")
	if err := os.WriteFile(control, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	r.write(t, "rewrite", pdf, output)
	liveEqual(t, livePerm(t, output), livePerm(t, control))
	if err := os.Chmod(output, 0o640); err != nil {
		t.Fatal(err)
	}
	r.write(t, "rewrite", pdf, output, "--force")
	liveEqual(t, livePerm(t, output), 0o640)

	target := filepath.Join("real", "rewritten.pdf")
	if err := os.Mkdir(r.path("real"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := r.path("rewrite-link.pdf")
	liveSymlink(t, target, link)
	r.write(t, "rewrite", pdf, link, "--force")
	liveCheckLink(t, link, target)
	liveEqual(t, r.pageCount(t, r.path(target)), 3)

	attached := r.attachedPDF(t, pdf, liveAttachmentID)
	attachmentTarget := r.path("real/attachment.bin")
	link = r.path("attachment-link.bin")
	liveSymlink(t, attachmentTarget, link)
	if err := os.WriteFile(attachmentTarget, []byte("previous attachment"), 0o640); err != nil {
		t.Fatal(err)
	}
	r.write(t, "attachment export", attached, link, "--attachment-id=report", "--force")
	liveCheckLink(t, link, attachmentTarget)
	if got := liveReadFile(t, attachmentTarget); !bytes.Equal(got, livePayload()) {
		t.Fatalf("attachment target contains %v, want %v", got, livePayload())
	}
	liveEqual(t, livePerm(t, attachmentTarget), 0o640)
}

func TestLiveFilePathSafety(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	alias := r.path("alias.pdf")
	liveSymlink(t, pdf, alias)
	problem := r.fail(t, "USAGE_INVALID", 2, "rewrite", pdf, alias, "--force")
	if !bytes.Contains([]byte(problem.Hint), []byte("--replace-input")) ||
		!bytes.Contains([]byte(problem.Hint), []byte("--force")) {
		t.Fatalf("same-file error lacks both flags: %s", problem.Hint)
	}
	r.fail(t, "USAGE_INVALID", 2, "rewrite", pdf, "-", "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "rewrite", r.dir, r.path("out.pdf"))

	liveWriteFile(t, r.path("@report.pdf"), liveReadFile(t, pdf))
	liveEqual(t, r.pageCount(t, "@report.pdf"), 3)

	template := r.path("report[1].pdf")
	conflict := liveWriteFile(t, r.path("report[1]-1.pdf"), []byte("keep until forced"))
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "page", "split", pdf, template)
	got := liveDecode[struct {
		Files    []string
		Progress []string
	}](t, r.qpdf(t, "page", "split", pdf, template, "--force", "--progress"))
	want := []string{conflict, r.path("report[1]-2.pdf"), r.path("report[1]-3.pdf")}
	if !slices.Equal(got.Files, want) {
		t.Fatalf("split files = %v, want %v", got.Files, want)
	}
	liveEqual(t, r.pageCount(t, conflict), 1)
	if !slices.Contains(got.Progress, "qpdf: "+template+": write progress: 100%") {
		t.Fatalf("split progress = %q, want a 100%% line", got.Progress)
	}
}

func TestLiveSymlinkParentAndAliasedPatternGuards(t *testing.T) {
	r := newLiveRun(t)
	three := r.pdf(t)
	one := r.path("one.pdf")
	r.assertOutput(t, one, "page", "select", three, one, "--source", ".", "--range", "1")
	if err := os.MkdirAll(r.path("real/inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	liveWriteFile(t, r.path("real/2"), liveReadFile(t, one))
	liveWriteFile(t, r.path("2"), liveReadFile(t, three))
	liveSymlink(t, "real/inner", r.path("link"))
	out := r.path("from-symlink-parent.pdf")
	r.assertOutput(t, out, "page", "select", out, "--empty", "--source", "link/../2")
	liveEqual(t, r.pageCount(t, out), 1)

	realIn := liveWriteFile(t, r.path("real/in.pdf"), liveReadFile(t, one))
	wantBytes := liveReadFile(t, realIn)
	liveSymlink(t, realIn, r.path("pfx-4"))
	r.fail(t, "USAGE_INVALID", 2, "json", "write", realIn, r.path("out.json"), "--stream-data=file", "--stream-prefix=pfx", "--force")
	if got := liveReadFile(t, realIn); !bytes.Equal(got, wantBytes) {
		t.Fatalf("input changed after refused sidecar alias overwrite")
	}
	liveSymlink(t, realIn, r.path("sl-1.pdf"))
	r.fail(t, "USAGE_INVALID", 2, "page", "split", realIn, r.path("sl.pdf"), "--force")
	if got := liveReadFile(t, realIn); !bytes.Equal(got, wantBytes) {
		t.Fatalf("input changed after refused split alias overwrite")
	}

	liveSymlink(t, realIn, r.path("real/spfx-4"))
	r.fail(t, "USAGE_INVALID", 2, "json", "write", realIn, r.path("out2.json"), "--stream-data=file", liveFlag("stream-prefix", r.path("link")+"/../spfx"), "--force")
	if got := liveReadFile(t, realIn); !bytes.Equal(got, wantBytes) {
		t.Fatalf("input changed after symlink-parent sidecar alias overwrite")
	}
	liveSymlink(t, realIn, r.path("real/ssl-1.pdf"))
	r.fail(t, "USAGE_INVALID", 2, "page", "split", realIn, r.path("link")+"/../ssl.pdf", "--force")
	if got := liveReadFile(t, realIn); !bytes.Equal(got, wantBytes) {
		t.Fatalf("input changed after symlink-parent split alias overwrite")
	}
}

func TestLiveRejectsInvalidOutputSymlinks(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	liveWriteFile(t, r.path("regular"), nil)
	for _, tc := range []struct{ name, target string }{
		{"dangling", "missing/output.pdf"},
		{"loop", "loop"},
		{"non-directory", "regular/output.pdf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			link := r.path(tc.name)
			liveSymlink(t, tc.target, link)
			r.fail(t, "USAGE_INVALID", 2, "rewrite", pdf, link, "--force")
			liveCheckLink(t, link, tc.target)
		})
	}
}

func liveSymlink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func liveCheckLink(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	if err != nil {
		t.Fatal(err)
	}
	liveEqual(t, got, target)
}

func livePerm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}
