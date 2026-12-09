package qpdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveConsent proves that a write asks consent for each file that it
// would replace, even when its name holds a glob character. The answer
// names those files, and a published output gets mode 0644.
func TestLiveConsent(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	write := func(name, text string) string {
		if err := os.WriteFile(out(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return out(name)
	}
	// refused requires CONFIRMATION_REQUIRED, an answer that names each
	// path, and the paths unchanged.
	refused := func(t *testing.T, r result, paths ...string) {
		t.Helper()
		fails(t, r, 2, "CONFIRMATION_REQUIRED")
		message, _ := at(r.data, "errors", 0, "message").(string)
		for _, path := range paths {
			if !strings.Contains(message, path) {
				t.Fatalf("the answer %q does not name %s", message, path)
			}
		}
	}
	t.Run("stream files whose prefix holds a glob character", func(t *testing.T) {
		kept := write("d[x]-11", "kept")
		r := ncly(t, dir, "json", "export", f["plain.pdf"], "--streams", "file", "--stream-prefix", out("d[x]"), "-o", out("d.json"))
		refused(t, r, kept)
		if read(t, kept) != "kept" {
			t.Fatal("a refused export replaced a stream file")
		}
	})
	t.Run("a first pass file whose name holds a glob character", func(t *testing.T) {
		pass1 := write("p[1].txt", "kept")
		refused(t, ncly(t, dir, "rewrite", f["plain.pdf"], "--linearize", "--linearize-pass1", pass1, "-o", out("lin.pdf")), pass1)
		if read(t, pass1) != "kept" {
			t.Fatal("a refused rewrite replaced the first pass file")
		}
	})
	t.Run("an in-place rewrite names its first pass file", func(t *testing.T) {
		path := write("inplace.pdf", read(t, f["plain.pdf"]))
		pass1 := write("pass1.txt", "kept")
		refused(t, ncly(t, dir, "rewrite", path, "--in-place", "--linearize", "--linearize-pass1", pass1), path, pass1)
	})
	t.Run("a password file named -", func(t *testing.T) {
		// qpdf reads a password file named - from stdin, so the client
		// must keep such a name a path.
		pw, opw := passwordFiles(t, dir)
		ok(t, dir, "encryption", "add", f["plain.pdf"], "-o", out("enc.pdf"), "--bits", "256", "--user-password-file", pw, "--owner-password-file", opw)
		write("-", "secret\n")
		equal(t, ok(t, dir, "pages", "count", out("enc.pdf"), "--password-file=-"), 3, "pages")
	})
	t.Run("an output gets mode 0644", func(t *testing.T) {
		ok(t, dir, "rewrite", f["plain.pdf"], "-o", out("mode.pdf"))
		info, err := os.Stat(out("mode.pdf"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Fatalf("got mode %v, want 0644", info.Mode().Perm())
		}
	})
}
