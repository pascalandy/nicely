package qpdf

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLiveRewrite proves each job of qpdf rewrite on the test target.
func TestLiveRewrite(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	header := func(name string) string { return read(t, out(name))[:32] }
	ok(t, dir, "images", "optimize", f["image.pdf"], "-o", out("jpeg.pdf"))
	ok(t, dir, "rewrite", f["words.pdf"], "--recompress-flate", "--compression-level", "1", "-o", out("level1.pdf"))
	imageFilter := func(name string) any {
		return at(exported(t, dir, out(name), "pages"), "pages", 0, "images", 0, "filter", 0)
	}
	runWrites(t, dir, []writeCase{
		{id: "rewrite", args: []string{"rewrite", f["plain.pdf"], "-o", out("rewritten.pdf")}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "check", out("rewritten.pdf")), true, "valid")
		}},
		{id: "object-streams", args: []string{"rewrite", f["plain.pdf"], "--object-streams", "generate", "-o", out("os.pdf")}, flags: []string{"--object-streams"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "xref", "list", out("os.pdf")), "compressed", "entries", 1, "type")
		}},
		{id: "compress-streams", args: []string{"rewrite", f["image.pdf"], "--compress-streams", "n", "-o", out("raw.pdf")}, flags: []string{"--compress-streams"}, check: func(t *testing.T, r result) {
			if n, _ := r.data["bytes"].(float64); n < 100000 {
				t.Fatalf("got %v bytes, want the 120000 bytes of the image without compression", n)
			}
		}},
		{id: "decode-level", args: []string{"rewrite", out("jpeg.pdf"), "--decode-level", "all", "-o", out("decoded.pdf")}, flags: []string{"--decode-level"}, check: func(t *testing.T, r result) {
			if got := imageFilter("decoded.pdf"); got != "/FlateDecode" {
				t.Fatalf("got the filter %v, want /FlateDecode instead of /DCTDecode", got)
			}
		}},
		{id: "recompress-flate", args: []string{"rewrite", out("level1.pdf"), "--recompress-flate", "-o", out("recompressed.pdf")}, flags: []string{"--recompress-flate"}, check: func(t *testing.T, r result) {
			if r.data["bytes"].(float64) >= float64(size(out("level1.pdf"))) {
				t.Fatalf("got %v bytes, want fewer than the level 1 input", r.data["bytes"])
			}
		}},
		{id: "compression-level", args: []string{"rewrite", f["words.pdf"], "--recompress-flate", "--compression-level", "9", "-o", out("level9.pdf")}, flags: []string{"--recompress-flate", "--compression-level"}, check: func(t *testing.T, r result) {
			if r.data["bytes"].(float64) >= float64(size(out("level1.pdf"))) {
				t.Fatalf("got %v bytes at level 9, want fewer than at level 1", r.data["bytes"])
			}
		}},
		{id: "normalize-content", args: []string{"rewrite", f["cr.pdf"], "--normalize-content", "y", "-o", out("lf.pdf")}, flags: []string{"--normalize-content"}, check: func(t *testing.T, r result) {
			ok(t, dir, "object", "stream", out("lf.pdf"), contentOf(t, dir, out("lf.pdf")), "-o", out("lf.txt"))
			has(t, read(t, out("lf.txt")), "\r", false)
		}},
		{id: "coalesce-contents", args: []string{"rewrite", f["deep.pdf"], "--coalesce-contents", "-o", out("one.pdf")}, flags: []string{"--coalesce-contents"}, check: func(t *testing.T, r result) {
			if n := contents(t, dir, out("one.pdf"), 2); n != 1 {
				t.Fatalf("page 2 has %d content streams, want 1", n)
			}
		}},
		{id: "newline-before-endstream", args: []string{"rewrite", f["plain.pdf"], "--newline-before-endstream", "-o", out("nl.pdf")}, flags: []string{"--newline-before-endstream"}, check: func(t *testing.T, r result) {
			has(t, read(t, out("rewritten.pdf")), "?>endstream", true)
			has(t, read(t, out("nl.pdf")), "?>\nendstream", true)
		}},
		{id: "preserve-unreferenced", args: []string{"rewrite", f["deep.pdf"], "--preserve-unreferenced", "-o", out("kept.pdf")}, flags: []string{"--preserve-unreferenced"}, check: func(t *testing.T, r result) {
			has(t, read(t, out("kept.pdf")), "(unreferenced)", true)
		}},
		{id: "min-version", args: []string{"rewrite", f["plain.pdf"], "--min-version", "2.0", "-o", out("v20.pdf")}, flags: []string{"--min-version"}, check: func(t *testing.T, r result) {
			has(t, header("v20.pdf"), "%PDF-2.0", true)
		}},
		{id: "force-version", args: []string{"rewrite", f["plain.pdf"], "--force-version", "1.4", "-o", out("v14.pdf")}, flags: []string{"--force-version"}, check: func(t *testing.T, r result) {
			has(t, header("v14.pdf"), "%PDF-1.4", true)
		}},
		{id: "qdf", args: []string{"rewrite", f["plain.pdf"], "--qdf", "-o", out("q.pdf")}, flags: []string{"--qdf"}, check: func(t *testing.T, r result) {
			has(t, header("q.pdf"), "%QDF-1.0", true)
			has(t, read(t, out("q.pdf")), "Original object ID", true)
		}},
		{id: "no-original-object-ids", args: []string{"rewrite", f["plain.pdf"], "--qdf", "--no-original-object-ids", "-o", out("q2.pdf")}, flags: []string{"--qdf", "--no-original-object-ids"}, check: func(t *testing.T, r result) {
			has(t, read(t, out("q2.pdf")), "Original object ID", false)
		}},
		{id: "linearize", args: []string{"rewrite", f["plain.pdf"], "--linearize", "-o", out("lin.pdf")}, flags: []string{"--linearize"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "linearization", "check", out("lin.pdf")), true, "linearized")
		}},
		{id: "linearize-pass1", args: []string{"rewrite", f["plain.pdf"], "--linearize", "--linearize-pass1", out("pass1.pdf"), "-o", out("lin2.pdf")}, flags: []string{"--linearize", "--linearize-pass1"}, check: func(t *testing.T, r result) {
			if size(out("pass1.pdf")) == 0 {
				t.Fatal("qpdf wrote no first pass")
			}
		}},
		{id: "remove-restrictions", args: []string{"rewrite", f["signed.pdf"], "--remove-restrictions", "-o", out("free.pdf")}, flags: []string{"--remove-restrictions"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("free.pdf"), "1"), "/Perms", false)
		}},
		{id: "deterministic-id", args: []string{"rewrite", f["plain.pdf"], "--deterministic-id", "-o", out("det1.pdf")}, flags: []string{"--deterministic-id"}, check: func(t *testing.T, r result) {
			ok(t, dir, "rewrite", f["plain.pdf"], "--deterministic-id", "-o", out("det2.pdf"))
			if read(t, out("det1.pdf")) != read(t, out("det2.pdf")) {
				t.Fatal("two runs gave other bytes")
			}
		}},
		{id: "static-id", args: []string{"rewrite", f["plain.pdf"], "--static-id", "-o", out("static.pdf")}, flags: []string{"--static-id"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("static.pdf"), "trailer"), "<31415926535897932384626433832795>", true)
		}},
		{id: "progress", args: []string{"rewrite", f["image.pdf"], "--progress", "-o", out("progress.pdf")}, flags: []string{"--progress"}, check: func(t *testing.T, r result) {
			steps, _ := r.data["progress"].([]any)
			if len(steps) == 0 || steps[len(steps)-1] != float64(100) {
				t.Fatalf("got the progress %v, want it to end at 100", steps)
			}
		}},
		{id: "no-warn", args: []string{"rewrite", f["damaged.pdf"], "--no-warn", "-o", out("nowarn.pdf")}, flags: []string{"--no-warn"}, check: func(t *testing.T, r result) {
			equal(t, r, "QPDF_WARNINGS_HIDDEN", "warnings", 0, "code")
			equal(t, r, nil, "warnings", 1)
		}},
		{id: "warning-exit-0", args: []string{"rewrite", f["damaged.pdf"], "--ignore-warnings", "-o", out("quiet.pdf")}, flags: []string{"--no-warn", "--warning-exit-0"}, check: func(t *testing.T, r result) {
			equal(t, r, nil, "warnings")
		}},
		{id: "report-memory-usage", args: []string{"rewrite", f["plain.pdf"], "--report-memory", "-o", out("memory.pdf")}, flags: []string{"--report-memory-usage"}, check: func(t *testing.T, r result) {
			if n, _ := r.data["memory_bytes"].(float64); n <= 0 {
				t.Fatalf("got %v bytes of memory, want more than 0", r.data["memory_bytes"])
			}
		}},
	})
}

// TestLiveRewriteInPlace proves --in-place, which replaces the input.
func TestLiveRewriteInPlace(t *testing.T) {
	dir, f := liveDir(t)
	path := filepath.Join(dir, "inplace.pdf")
	if err := os.WriteFile(path, []byte(read(t, f["other.pdf"])), 0o600); err != nil {
		t.Fatal(err)
	}
	fails(t, ncly(t, dir, "rewrite", path, "--in-place", "--linearize"), 2, "CONFIRMATION_REQUIRED")
	runWrites(t, dir, []writeCase{
		{id: "replace-input", args: []string{"rewrite", path, "--in-place", "--linearize", "--force"}, flags: []string{"--replace-input"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "linearization", "check", path), true, "linearized")
		}},
	})
}

// contentOf returns the object number of the first content stream of the
// first page of pdf.
func contentOf(t *testing.T, dir, pdf string) string {
	t.Helper()
	ref, _ := at(ok(t, dir, "pages", "list", pdf).data, "pages", 0, "contents", 0).(string)
	return ref[:len(ref)-4]
}
