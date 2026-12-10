package qpdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readCase is one call of a command that only reads, with its check.
type readCase struct {
	id    string
	args  []string
	check func(t *testing.T, r result)
}

// runReads runs each case, which must succeed, then its check.
func runReads(t *testing.T, dir string, cases []readCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) { c.check(t, ok(t, dir, c.args...)) })
	}
}

// problems returns the problems of a check, joined by line breaks.
func problems(r result) string {
	list, _ := r.data["problems"].([]any)
	var lines []string
	for _, p := range list {
		s, _ := p.(string)
		lines = append(lines, s)
	}
	return strings.Join(lines, "\n")
}

// TestLiveInspect proves each job that reads the structure of a PDF.
func TestLiveInspect(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	ok(t, dir, "rewrite", f["plain.pdf"], "--linearize", "-o", out("lin.pdf"))
	ok(t, dir, "rewrite", f["plain.pdf"], "--object-streams", "generate", "-o", out("xs.pdf"))
	runReads(t, dir, []readCase{
		{id: "check", args: []string{"check", f["plain.pdf"]}, check: func(t *testing.T, r result) {
			equal(t, r, true, "valid")
			equal(t, r, "1.7", "pdf_version")
		}},
		{id: "parser-max-nesting", args: []string{"check", f["deep.pdf"], "--max-nesting", "5"}, check: func(t *testing.T, r result) {
			has(t, problems(r), "limits error(parser-max-nesting)", true)
		}},
		{id: "parser-max-container-size", args: []string{"check", f["deep.pdf"], "--max-container", "2"}, check: func(t *testing.T, r result) {
			has(t, problems(r), "limits error(parser-max-container-size)", true)
		}},
		{id: "parser-max-container-size-damaged", args: []string{"check", f["junk.pdf"], "--max-container-damaged", "10"}, check: func(t *testing.T, r result) {
			has(t, problems(r), "limits error(parser-max-container-size-damaged)", true)
		}},
		{id: "parser-max-errors", args: []string{"check", f["junk.pdf"], "--max-errors", "2"}, check: func(t *testing.T, r result) {
			has(t, problems(r), "limits error(parser-max-errors)", true)
		}},
		{id: "max-stream-filters", args: []string{"check", f["deep.pdf"], "--max-filters", "2"}, check: func(t *testing.T, r result) {
			has(t, problems(r), "limits error(max-stream-filters)", true)
		}},
		{id: "no-default-limits", args: []string{"check", f["filters.pdf"], "--no-default-limits"}, check: func(t *testing.T, r result) {
			equal(t, r, true, "valid")
			has(t, problems(ok(t, dir, "check", f["filters.pdf"])), "limits error(max-stream-filters)", true)
		}},
		{id: "check-linearization", args: []string{"linearization", "check", out("lin.pdf")}, check: func(t *testing.T, r result) {
			equal(t, r, true, "linearized")
			equal(t, r, true, "valid")
			equal(t, ok(t, dir, "linearization", "check", f["plain.pdf"]), false, "linearized")
		}},
		{id: "show-npages", args: []string{"pages", "count", f["plain.pdf"]}, check: func(t *testing.T, r result) {
			equal(t, r, 3, "pages")
		}},
		{id: "show-pages", args: []string{"pages", "list", f["plain.pdf"]}, check: func(t *testing.T, r result) {
			equal(t, r, 3, "pages", 2, "number")
			equal(t, r, "11 0 R", "pages", 0, "contents", 0)
		}},
		{id: "show-pages-images", args: []string{"pages", "list", f["image.pdf"], "--images"}, check: func(t *testing.T, r result) {
			equal(t, r, "/Im1", "pages", 0, "images", 0, "name")
			equal(t, r, 200, "pages", 0, "images", 0, "width")
		}},
		{id: "show-xref", args: []string{"xref", "list", f["plain.pdf"]}, check: func(t *testing.T, r result) {
			equal(t, r, "uncompressed", "entries", 0, "type")
			equal(t, r, 15, "entries", 0, "fields", "offset")
		}},
		{id: "show-object", args: []string{"object", "show", f["plain.pdf"], "1"}, check: func(t *testing.T, r result) {
			has(t, r.data["value"].(string), "/Type /Catalog", true)
		}},
	})
	t.Run("suppress-recovery", func(t *testing.T) {
		// qpdf repairs the cross-reference table of damaged.pdf, unless
		// --no-recovery stops it.
		has(t, problems(ok(t, dir, "check", f["damaged.pdf"])), "Attempting to reconstruct cross-reference table", true)
		fails(t, ncly(t, dir, "check", f["damaged.pdf"], "--no-recovery"), 1, "QPDF_PDF_UNREADABLE") // id: "suppress-recovery"
	})
	t.Run("check-findings", func(t *testing.T) {
		// qpdf check exits 2 after the ERROR: lines of its findings, which
		// the answer keeps as problems of a file that is not valid.
		r := ok(t, dir, "check", f["badflate.pdf"])
		equal(t, r, false, "valid")
		has(t, problems(r), "errors while decoding content stream", true)
	})
	t.Run("ignore-xref-streams", func(t *testing.T) {
		// Each object of xs.pdf is in an object stream, which only its
		// cross-reference stream finds, so the file reads only without it.
		equal(t, ok(t, dir, "check", out("xs.pdf")), true, "valid")
		fails(t, ncly(t, dir, "check", out("xs.pdf"), "--ignore-xref-streams"), 1, "QPDF_PDF_UNREADABLE") // id: "ignore-xref-streams"
	})
	t.Run("show-linearization", func(t *testing.T) {
		r := ncly(t, dir, "linearization", "show", out("lin.pdf"))
		has(t, r.stdout, "linearization data", true) // id: "show-linearization"
	})
	t.Run("streams", func(t *testing.T) {
		runWrites(t, dir, []writeCase{
			{id: "stream-filtered", args: []string{"object", "stream", f["deep.pdf"], "11", "-o", out("filtered.txt")}, flags: []string{"--show-object", "--filtered-stream-data"}, check: func(t *testing.T, r result) {
				has(t, read(t, out("filtered.txt")), "BT /F1 12 Tf 72 720 Td (Deep) Tj ET", true)
			}},
			{id: "stream-raw", args: []string{"object", "stream", f["deep.pdf"], "11", "--raw", "-o", out("raw.txt")}, flags: []string{"--show-object", "--raw-stream-data"}, check: func(t *testing.T, r result) {
				has(t, read(t, out("raw.txt")), "(Deep)", false)
				equal(t, r, float64(size(out("raw.txt"))), "bytes")
			}},
		})
	})
}

// TestLivePasswords proves each job that reads the encryption of a PDF.
func TestLivePasswords(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	secret := func(name, text string) string {
		if err := os.WriteFile(out(name), []byte(text+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return out(name)
	}
	pw, opw, cafe, hex := secret("pw.txt", "secret"), secret("opw.txt", "owner"), secret("cafe.txt", "café"), secret("hex.txt", "636166c3a9")
	ok(t, dir, "encryption", "add", f["plain.pdf"], "-o", out("enc.pdf"), "--bits", "256", "--user-password-file", pw, "--owner-password-file", opw, "--print", "low")
	ok(t, dir, "encryption", "add", f["plain.pdf"], "-o", out("r6.pdf"), "--bits", "256", "--user-password-file", cafe, "--owner-password-file", opw)
	ok(t, dir, "encryption", "add", f["plain.pdf"], "-o", out("aes.pdf"), "--bits", "128", "--use-aes", "y", "--user-password-file", cafe, "--owner-password-file", opw)
	key, _ := ok(t, dir, "encryption", "show", out("enc.pdf"), "--password-file", pw, "--reveal").data["encryption_key"].(string)
	keyFile := secret("key.txt", key)
	runReads(t, dir, []readCase{
		{id: "show-encryption", args: []string{"encryption", "show", out("enc.pdf"), "--password-file", pw}, check: func(t *testing.T, r result) {
			equal(t, r, 6, "r")
			equal(t, r, "user", "supplied_password")
			equal(t, r, false, "permissions", "print_high_resolution")
		}},
		{id: "show-encryption-key", args: []string{"encryption", "show", out("enc.pdf"), "--password-file", opw, "--reveal"}, check: func(t *testing.T, r result) {
			if k, _ := r.data["encryption_key"].(string); len(k) != 64 {
				t.Fatalf("got the key %q, want 64 hex digits", k)
			}
		}},
		{id: "is-encrypted", args: []string{"encryption", "status", out("enc.pdf")}, check: func(t *testing.T, r result) {
			equal(t, r, true, "encrypted")
			equal(t, ok(t, dir, "encryption", "status", f["plain.pdf"]), false, "encrypted")
		}},
		{id: "requires-password", args: []string{"password", "check", out("enc.pdf"), "--password-file", pw}, check: func(t *testing.T, r result) {
			equal(t, r, true, "password_correct")
			equal(t, ok(t, dir, "password", "check", out("enc.pdf"), "--password-file", opw), true, "password_correct")
			equal(t, ok(t, dir, "password", "check", out("enc.pdf")), false, "password_correct")
		}},
		{id: "password-file", args: []string{"pages", "count", out("enc.pdf"), "--password-file", pw}, check: func(t *testing.T, r result) {
			equal(t, r, 3, "pages")
			fails(t, ncly(t, dir, "pages", "count", out("enc.pdf")), 2, "QPDF_PASSWORD_INVALID")
		}},
		{id: "password-mode", args: []string{"password", "check", out("r6.pdf"), "--password-file", hex, "--password-mode", "hex-bytes"}, check: func(t *testing.T, r result) {
			equal(t, r, true, "password_correct")
			equal(t, ok(t, dir, "password", "check", out("r6.pdf"), "--password-file", hex), false, "password_correct")
		}},
		{id: "password-is-hex-key", args: []string{"password", "check", out("enc.pdf"), "--password-file", keyFile, "--hex"}, check: func(t *testing.T, r result) {
			equal(t, r, true, "password_correct")
		}},
		{id: "suppress-password-recovery", args: []string{"password", "check", out("aes.pdf"), "--password-file", cafe, "--no-password-recovery"}, check: func(t *testing.T, r result) {
			equal(t, r, false, "password_correct")
			equal(t, ok(t, dir, "password", "check", out("aes.pdf"), "--password-file", cafe), true, "password_correct")
		}},
	})
}
