package qpdf

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLivePages proves each job that selects, splits, rotates, stacks, or
// labels pages.
func TestLivePages(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	pw, opw := out("pw.txt"), out("opw.txt")
	for path, text := range map[string]string{pw: "secret\n", opw: "owner\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ok(t, dir, "encryption", "add", f["plain.pdf"], "-o", out("enc.pdf"), "--bits", "256", "--user-password-file", pw, "--owner-password-file", opw)
	count := func(t *testing.T, name string, want int) {
		t.Helper()
		if got := pages(t, dir, out(name)); got != want {
			t.Fatalf("%s has %d pages, want %d", name, got, want)
		}
	}
	// layered requires each page of name to draw a layer or not. qpdf
	// draws the page and its layer as the form XObjects /Fx0 and /Fx1.
	layered := func(t *testing.T, name string, want ...bool) {
		t.Helper()
		for i, layer := range want {
			has(t, object(t, dir, out(name), page(t, dir, out(name), i+1)), "/Fx1", layer)
		}
	}
	runWrites(t, dir, []writeCase{
		{id: "pages-select", args: []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "-o", out("merged.pdf")}, flags: []string{"--pages", "--file"}, check: func(t *testing.T, r result) {
			count(t, "merged.pdf", 5)
			has(t, object(t, dir, out("merged.pdf"), "trailer"), "/Info", true)
		}},
		{id: "pages-select-range", args: []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "--range", "1-2", "--range", "z", "-o", out("ranged.pdf")}, flags: []string{"--pages", "--file", "--range"}, check: func(t *testing.T, r result) {
			count(t, "ranged.pdf", 3)
		}},
		{id: "pages-select-empty", args: []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "--empty", "-o", out("bare.pdf")}, flags: []string{"--empty", "--pages", "--file"}, check: func(t *testing.T, r result) {
			count(t, "bare.pdf", 5)
			has(t, object(t, dir, out("bare.pdf"), "trailer"), "/Info", false)
		}},
		{id: "pages-select-password", args: []string{"pages", "select", f["other.pdf"], out("enc.pdf"), "--password-file", pw, "-o", out("unlocked.pdf")}, flags: []string{"--pages", "--file", "--password"}, check: func(t *testing.T, r result) {
			count(t, "unlocked.pdf", 5)
		}},
		{id: "pages-collate", args: []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "--collate", "1", "-o", out("collated.pdf")}, flags: []string{"--collate", "--pages", "--file"}, check: func(t *testing.T, r result) {
			ok(t, dir, "object", "stream", out("collated.pdf"), contentOfPage(t, dir, out("collated.pdf"), 2), "-o", out("page2.txt"))
			has(t, read(t, out("page2.txt")), "(Page 1)", true)
		}},
		{id: "keep-files-open", args: []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "--keep-files-open", "n", "-o", out("closed.pdf")}, flags: []string{"--keep-files-open", "--pages", "--file"}, check: func(t *testing.T, r result) {
			count(t, "closed.pdf", 5)
		}},
		{id: "keep-files-open-threshold", args: []string{"pages", "select", f["plain.pdf"], f["other.pdf"], "--keep-files-open-threshold", "1", "-o", out("threshold.pdf")}, flags: []string{"--keep-files-open-threshold", "--pages", "--file"}, check: func(t *testing.T, r result) {
			count(t, "threshold.pdf", 5)
		}},
		{id: "empty", args: []string{"pages", "select", "--empty", "-o", out("nothing.pdf")}, flags: []string{"--empty"}, check: func(t *testing.T, r result) {
			count(t, "nothing.pdf", 0)
		}},
		{id: "split-pages", args: []string{"pages", "split", f["plain.pdf"], "-o", out("parts")}, flags: []string{"--split-pages"}, check: func(t *testing.T, r result) {
			files, _ := r.data["files"].([]any)
			if len(files) != 3 || pages(t, dir, files[2].(string)) != 1 {
				t.Fatalf("got the files %v, want 3 files of one page", files)
			}
		}},
		{id: "split-unreferenced", args: []string{"pages", "split", f["unused.pdf"], "--unreferenced", "yes", "-o", out("lean")}, flags: []string{"--split-pages", "--remove-unreferenced-resources"}, check: func(t *testing.T, r result) {
			file, _ := at(r.data, "files", 0).(string)
			has(t, object(t, dir, file, page(t, dir, file, 1)), "/Unused", false)
		}},
		{id: "rotate", args: []string{"pages", "rotate", f["plain.pdf"], "--angle", "+90", "--range", "1", "-o", out("turned.pdf")}, flags: []string{"--rotate"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("turned.pdf"), page(t, dir, out("turned.pdf"), 1)), "/Rotate 90", true)
			has(t, object(t, dir, out("turned.pdf"), page(t, dir, out("turned.pdf"), 2)), "/Rotate", false)
		}},
		{id: "flatten-rotation", args: []string{"pages", "rotate", f["rotated.pdf"], "--flatten", "-o", out("upright.pdf")}, flags: []string{"--flatten-rotation"}, check: func(t *testing.T, r result) {
			has(t, object(t, dir, out("upright.pdf"), page(t, dir, out("upright.pdf"), 1)), "/Rotate", false)
		}},
		{id: "overlay", args: []string{"pages", "overlay", f["plain.pdf"], "--with", f["other.pdf"], "-o", out("over.pdf")}, flags: []string{"--overlay", "--file"}, check: func(t *testing.T, r result) {
			layered(t, "over.pdf", true, true, false)
		}},
		{id: "overlay-to", args: []string{"pages", "overlay", f["plain.pdf"], "--with", f["other.pdf"], "--to", "2", "-o", out("over-to.pdf")}, flags: []string{"--overlay", "--file", "--to"}, check: func(t *testing.T, r result) {
			layered(t, "over-to.pdf", false, true, false)
		}},
		{id: "overlay-from", args: []string{"pages", "overlay", f["plain.pdf"], "--with", f["other.pdf"], "--from", "2", "-o", out("over-from.pdf")}, flags: []string{"--overlay", "--file", "--from"}, check: func(t *testing.T, r result) {
			layered(t, "over-from.pdf", true, false, false)
		}},
		{id: "overlay-repeat", args: []string{"pages", "overlay", f["plain.pdf"], "--with", f["other.pdf"], "--from", "1", "--repeat", "2", "-o", out("over-repeat.pdf")}, flags: []string{"--overlay", "--file", "--from", "--repeat"}, check: func(t *testing.T, r result) {
			layered(t, "over-repeat.pdf", true, true, true)
		}},
		{id: "overlay-password", args: []string{"pages", "overlay", f["other.pdf"], "--with", out("enc.pdf"), "--with-password-file", pw, "-o", out("over-locked.pdf")}, flags: []string{"--overlay", "--file", "--password"}, check: func(t *testing.T, r result) {
			layered(t, "over-locked.pdf", true, true)
		}},
		{id: "underlay", args: []string{"pages", "underlay", f["plain.pdf"], "--with", f["other.pdf"], "-o", out("under.pdf")}, flags: []string{"--underlay", "--file"}, check: func(t *testing.T, r result) {
			layered(t, "under.pdf", true, true, false)
		}},
		{id: "set-page-labels", args: []string{"labels", "set", f["plain.pdf"], "1:r", "3:D/5/A-", "-o", out("labels.pdf")}, flags: []string{"--set-page-labels"}, check: func(t *testing.T, r result) {
			labels, _ := exported(t, dir, out("labels.pdf"), "pagelabels")["pagelabels"].([]any)
			if len(labels) != 2 || at(labels, 1, "label", "/P") != "u:A-" {
				t.Fatalf("got the labels %v, want 1:r and 3:D/5/A-", labels)
			}
		}},
		{id: "remove-page-labels", args: []string{"labels", "remove", out("labels.pdf"), "-o", out("nolabels.pdf")}, flags: []string{"--remove-page-labels"}, check: func(t *testing.T, r result) {
			if labels, _ := exported(t, dir, out("nolabels.pdf"), "pagelabels")["pagelabels"].([]any); len(labels) != 0 {
				t.Fatalf("got the labels %v, want none", labels)
			}
		}},
	})
}

// contentOfPage returns the object number of the first content stream of
// page n of pdf.
func contentOfPage(t *testing.T, dir, pdf string, n int) string {
	t.Helper()
	ref, _ := at(ok(t, dir, "pages", "list", pdf).data, "pages", n-1, "contents", 0).(string)
	return ref[:len(ref)-4]
}
