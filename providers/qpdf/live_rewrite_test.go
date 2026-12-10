package qpdf

import (
	"bytes"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func TestLiveRewriteCopy(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("copy.pdf")
	r.write(t, "rewrite", pdf, out)
	liveWidthsEqual(t, r, out, 100, 120, 140) // job: rewrite-copy
}

func TestLiveRewriteQDF(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("readable.pdf")
	r.write(t, "rewrite", pdf, out, "--qdf", "--normalize-content=y", "--newline-before-endstream", "--coalesce-contents")
	contents := r.inspectPages(t, out)[0].Contents
	liveEqual(t, len(contents), 1)
	data := liveReadFile(t, out)
	if !bytes.Contains(data, []byte("%QDF-1.0")) || !bytes.Contains(data, []byte("0 0 1 rg")) { // job: rewrite-qdf
		t.Fatal("QDF output does not contain the coalesced readable drawing")
	}
}

func TestLiveRewriteStreamsCompress(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("compressed.pdf")
	r.write(t, "rewrite", pdf, out, "--compress-streams=y", "--recompress-flate",
		"--decode-level=generalized", "--compression-level=9", "--object-streams=generate")
	entries := liveDecode[struct{ Entries []xrefEntry }](t, r.qpdf(t, "inspect", "xref", out)).Entries
	var compressed int
	for _, entry := range entries {
		if entry.Compressed {
			compressed++
		}
	}
	if compressed == 0 || r.pageCount(t, out) != 3 { // job: rewrite-streams-compress
		t.Fatal("expected a valid three-page PDF with objects stored in an object stream")
	}
}

func TestLiveRewriteStreamData(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("uncompressed.pdf")
	r.write(t, "rewrite", pdf, out, "--stream-data=uncompress", "--no-original-object-ids",
		"--preserve-unreferenced", "--remove-unreferenced-resources=yes", "--force")
	ref := r.firstContent(t, out)
	raw := r.inspectObject(t, out, liveObjectFlag(ref), "--stream-data=raw")
	liveEqual(t, string(raw), liveDrawing) // job: rewrite-stream-data
}

func TestLiveRewriteVersions(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("version.pdf")
	r.write(t, "rewrite", pdf, out, "--min-version=1.6", "--force-version=1.5")
	liveEqual(t, r.check(t, out).Version, "1.5") // job: rewrite-versions
}

func TestLiveRewriteReplaceInput(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	liveEqual(t, r.check(t, pdf).Version, "1.7")
	if err := os.Chmod(pdf, 0o640); err != nil {
		t.Fatal(err)
	}
	plan := liveDecode[struct {
		Pending []pendingCheck `json:"pending_checks"`
	}](t, r.qpdf(t, "rewrite", pdf, "--replace-input", "--dry-run"))
	if !slices.ContainsFunc(plan.Pending, func(check pendingCheck) bool {
		return check.ID == "qpdf.backup" && bytes.Contains([]byte(check.Message), []byte(".~qpdf-orig"))
	}) {
		t.Errorf("missing backup pending check: %+v", plan.Pending)
	}
	got := liveDecode[fields](t, r.qpdf(t, "rewrite", pdf, "--replace-input", "--force", "--force-version=1.6"))
	liveEqual(t, got["output"], any(pdf))
	if _, present := got["backup_output"]; present {
		t.Errorf("clean rewrite reported a backup: %v", got["backup_output"])
	}
	if _, err := os.Lstat(pdf + ".~qpdf-orig"); !os.IsNotExist(err) {
		t.Fatalf("clean rewrite backup: want missing file, got %v", err)
	}
	liveEqual(t, livePerm(t, pdf), 0o640)
	liveEqual(t, r.check(t, pdf).Version, "1.6") // job: rewrite-replace-input
}

func TestLiveRewriteReplaceInputSymlink(t *testing.T) {
	r := newLiveRun(t)
	pdf, link := r.damagedXrefPDF(t, r.pdf(t)), r.path("input-link.pdf")
	if err := os.Chmod(pdf, 0o640); err != nil {
		t.Fatal(err)
	}
	original := liveReadFile(t, pdf)
	liveSymlink(t, "damaged-xref.pdf", link)
	got := liveDecode[struct {
		liveEnvelope
		Output       string
		BackupOutput string `json:"backup_output"`
	}](t, r.qpdf(t, "rewrite", link, "--replace-input", "--force", "--force-version=1.6"))
	liveEqual(t, got.Output, link)
	liveEqual(t, got.BackupOutput, pdf+".~qpdf-orig")
	if !bytes.Equal(liveReadFile(t, got.BackupOutput), original) {
		t.Fatal("backup does not contain the original PDF")
	}
	liveEqual(t, len(got.Warnings), 1)
	liveEqual(t, got.Warnings[0].Code, "QPDF_WARNINGS")
	liveCheckLink(t, link, "damaged-xref.pdf")
	liveEqual(t, livePerm(t, pdf), 0o640)
	liveEqual(t, r.check(t, pdf).Version, "1.6")
}

func TestLiveRewriteReplaceInputBackupWithWarningOptions(t *testing.T) {
	for _, option := range []string{"password-file", "warning-exit-0", "no-warn"} {
		t.Run(option, func(t *testing.T) {
			r := newLiveRun(t)
			pdf := r.damagedXrefPDF(t, r.pdf(t))
			original := liveReadFile(t, pdf)
			backup := liveWriteFile(t, pdf+".~qpdf-orig", []byte("old backup"))
			flag := "--" + option
			if option == "password-file" {
				password := liveWriteFile(t, r.path("rewrite-password"), []byte("fixture-password\n"))
				flag = liveFlag(option, password)
			}
			got := liveDecode[fields](t, r.qpdf(t, "rewrite", pdf, "--replace-input", "--force", flag))
			liveEqual(t, got["backup_output"], any(backup))
			if !bytes.Equal(liveReadFile(t, backup), original) {
				t.Fatal("backup does not contain the original PDF")
			}
			liveEqual(t, r.pageCount(t, pdf), 3)
		})
	}
}

func TestLiveRewriteTextProgress(t *testing.T) {
	r := newLiveRun(t)
	pdf, output := r.pdf(t), r.path("progress.pdf")
	stdout, stderr, exit := r.invokeMode(t, false, false, "qpdf", "rewrite", pdf, output, "--progress")
	if exit != 0 || !bytes.Contains(stdout, []byte("write progress: 100%")) {
		t.Fatalf("rewrite exited %d, want progress through 100%%: %s %s", exit, stdout, stderr)
	}
}

func TestLiveOptimizeImages(t *testing.T) {
	r := newLiveRun(t)
	out := r.path("optimized.pdf")
	rng := rand.New(rand.NewPCG(1, 2))
	pixels := make([]byte, 64*64)
	for i := range pixels {
		pixels[i] = byte(118 + rng.IntN(21))
	}
	_, pdf := r.fixture(t, fields{"obj:7 0 R": liveStream(fields{
		"/Type": "/XObject", "/Subtype": "/Image", "/Width": 64, "/Height": 64,
		"/ColorSpace": "/DeviceGray", "/BitsPerComponent": 8,
	}, pixels)})
	liveAssertImageFilter(t, r, pdf, "/FlateDecode")
	r.write(t, "optimize-images", pdf, out, "--jpeg-quality=80", "--keep-inline-images",
		"--oi-min-area=0", "--oi-min-height=0", "--oi-min-width=0", "--externalize-inline-images", "--ii-min-bytes=0")
	liveEqual(t, r.check(t, out).Version, "1.7")
	liveAssertImageFilter(t, r, out, "/DCTDecode") // job: optimize-images
}

func liveAssertImageFilter(t *testing.T, r liveRun, pdf, filter string) {
	t.Helper()
	images := r.inspectPages(t, pdf, "--with-images")[0].Images
	liveEqual(t, len(images), 1)
	liveEqual(t, images[0].Width, 64)
	liveEqual(t, images[0].Height, 64)
	dict := r.inspectObject(t, pdf, liveObjectFlag(images[0].Ref))
	if !bytes.Contains(dict, []byte("/Filter "+filter+" ")) {
		t.Fatalf("missing image filter %s: %q", filter, dict)
	}
}

func TestLiveAtomicOverwriteFailurePreservesTarget(t *testing.T) {
	r := newLiveRun(t)
	pdf, _ := r.lockedPDF(t, r.pdf(t))
	want := []byte("preexisting output")
	out := liveWriteFile(t, r.path("occupied.pdf"), want)
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "rewrite", pdf, out, "--force")
	if got := liveReadFile(t, out); !bytes.Equal(got, want) {
		t.Fatalf("failed overwrite replaced the output with %q", got)
	}
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if bytes.HasPrefix([]byte(entry.Name()), []byte(".ncly-qpdf-")) {
			t.Errorf("failed overwrite left %s", entry.Name())
		}
	}
}

func TestLiveRewriteReplaceInputFailureCleansTemp(t *testing.T) {
	t.Run("encrypted deterministic ID", func(t *testing.T) {
		r := newLiveRun(t)
		pdf, pw := r.lockedPDF(t, r.pdf(t))
		r.fail(t, "USAGE_INVALID", 2, "rewrite", pdf, "--replace-input", "--force",
			liveFlag("password-file", pw), "--deterministic-id")
		if _, err := os.Lstat(pdf + ".~qpdf-temp#"); !os.IsNotExist(err) {
			t.Fatalf("rewrite temp: want missing file, got %v", err)
		}
	})
	t.Run("backup path is a directory", func(t *testing.T) {
		r := newLiveRun(t)
		pdf := r.damagedXrefPDF(t, r.pdf(t))
		before := liveReadFile(t, pdf)
		backup := pdf + ".~qpdf-orig"
		if err := os.Mkdir(backup, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Remove(backup); err != nil {
				t.Error(err)
			}
		})
		r.fail(t, "RUNTIME", 1, "rewrite", pdf, "--replace-input", "--force")
		liveEqual(t, string(liveReadFile(t, pdf)), string(before))
		if _, err := os.Lstat(pdf + ".~qpdf-temp#"); !os.IsNotExist(err) {
			t.Fatalf("rewrite temp: want missing file, got %v", err)
		}
	})
}

func TestLiveRewriteReplaceInputPreservesExistingTemp(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	original := liveReadFile(t, pdf)
	const prior = "pre-existing file"
	temp := liveWriteFile(t, pdf+".~qpdf-temp#", []byte(prior))
	r.fail(t, "RUNTIME", 1, "rewrite", pdf, "--replace-input", "--force")
	liveEqual(t, string(liveReadFile(t, temp)), prior)
	liveEqual(t, string(liveReadFile(t, pdf)), string(original))
}
