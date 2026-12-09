package qpdf

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLiveEncryption proves each job that adds, removes, or copies the
// encryption of a PDF.
func TestLiveEncryption(t *testing.T) {
	dir, f := liveDir(t)
	out := func(name string) string { return filepath.Join(dir, name) }
	pw, opw := out("pw.txt"), out("opw.txt")
	for path, text := range map[string]string{pw: "secret\n", opw: "owner\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	add := func(name string, args ...string) []string {
		return append([]string{"encryption", "add", f["plain.pdf"], "-o", out(name)}, args...)
	}
	show := func(t *testing.T, name string) result {
		return ok(t, dir, "encryption", "show", out(name), "--password-file", opw)
	}
	allowed := func(t *testing.T, name, permission string, want bool) {
		t.Helper()
		equal(t, show(t, name), want, "permissions", permission)
	}
	// encryptDict returns the encryption dictionary of a file.
	encryptDict := func(t *testing.T, name string) string {
		trailer := object(t, dir, out(name), "trailer")
		_, rest, _ := strings.Cut(trailer, "/Encrypt ")
		return object(t, dir, out(name), strings.Fields(rest)[0])
	}
	runWrites(t, dir, []writeCase{
		{id: "encrypt", args: add("e256.pdf", "--bits", "256"), flags: []string{"--encrypt", "--bits"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "encryption", "status", out("e256.pdf")), true, "encrypted")
			equal(t, show(t, "e256.pdf"), 6, "r")
		}},
		{id: "encrypt-user-password", args: add("user.pdf", "--bits", "256", "--user-password-file", pw, "--owner-password-file", opw), flags: []string{"--encrypt", "--user-password", "--bits"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "password", "check", out("user.pdf")), false, "password_correct")
			equal(t, ok(t, dir, "password", "check", out("user.pdf"), "--password-file", pw), true, "password_correct")
		}},
		{id: "encrypt-owner-password", args: add("owner.pdf", "--bits", "256", "--owner-password-file", opw), flags: []string{"--encrypt", "--owner-password", "--bits"}, check: func(t *testing.T, r result) {
			equal(t, show(t, "owner.pdf"), "owner", "supplied_password")
		}},
		{id: "encrypt-accessibility", args: add("access.pdf", "--bits", "128", "--use-aes", "n", "--allow-weak-crypto", "--accessibility", "n"), flags: []string{"--allow-weak-crypto", "--encrypt", "--bits", "--accessibility"}, check: func(t *testing.T, r result) {
			allowed(t, "access.pdf", "extract_for_accessibility", false)
		}},
		{id: "encrypt-annotate", args: add("annotate.pdf", "--bits", "256", "--annotate", "n"), flags: []string{"--encrypt", "--bits", "--annotate"}, check: func(t *testing.T, r result) {
			allowed(t, "annotate.pdf", "modify_annotations", false)
		}},
		{id: "encrypt-assemble", args: add("assemble.pdf", "--bits", "256", "--assemble", "n"), flags: []string{"--encrypt", "--bits", "--assemble"}, check: func(t *testing.T, r result) {
			allowed(t, "assemble.pdf", "modify_document_assembly", false)
		}},
		{id: "encrypt-extract", args: add("extract.pdf", "--bits", "256", "--extract", "n"), flags: []string{"--encrypt", "--bits", "--extract"}, check: func(t *testing.T, r result) {
			allowed(t, "extract.pdf", "extract_for_any_purpose", false)
		}},
		{id: "encrypt-form", args: add("formfill.pdf", "--bits", "256", "--form", "n"), flags: []string{"--encrypt", "--bits", "--form"}, check: func(t *testing.T, r result) {
			allowed(t, "formfill.pdf", "modify_forms", false)
		}},
		{id: "encrypt-modify", args: add("modify.pdf", "--bits", "256", "--modify", "none"), flags: []string{"--encrypt", "--bits", "--modify"}, check: func(t *testing.T, r result) {
			allowed(t, "modify.pdf", "modify_document_assembly", false)
			allowed(t, "modify.pdf", "modify_other", false)
		}},
		{id: "encrypt-modify-other", args: add("modother.pdf", "--bits", "256", "--modify-other", "n"), flags: []string{"--encrypt", "--bits", "--modify-other"}, check: func(t *testing.T, r result) {
			allowed(t, "modother.pdf", "modify_other", false)
			allowed(t, "modother.pdf", "modify_forms", true)
		}},
		{id: "encrypt-print", args: add("print.pdf", "--bits", "256", "--print", "none"), flags: []string{"--encrypt", "--bits", "--print"}, check: func(t *testing.T, r result) {
			allowed(t, "print.pdf", "print_low_resolution", false)
		}},
		{id: "encrypt-cleartext-metadata", args: add("clear.pdf", "--bits", "256", "--cleartext-metadata"), flags: []string{"--encrypt", "--bits", "--cleartext-metadata"}, check: func(t *testing.T, r result) {
			has(t, encryptDict(t, "clear.pdf"), "/EncryptMetadata false", true)
		}},
		{id: "encrypt-use-aes", args: add("aes.pdf", "--bits", "128", "--use-aes", "y"), flags: []string{"--encrypt", "--bits", "--use-aes"}, check: func(t *testing.T, r result) {
			equal(t, show(t, "aes.pdf"), "AESv2", "methods", "stream_encryption")
		}},
		{id: "encrypt-force-v4", args: add("v4.pdf", "--bits", "128", "--use-aes", "n", "--allow-weak-crypto", "--force-v4"), flags: []string{"--encrypt", "--bits", "--force-V4"}, check: func(t *testing.T, r result) {
			has(t, encryptDict(t, "v4.pdf"), "/V 4", true)
		}},
		{id: "encrypt-force-r5", args: add("r5.pdf", "--bits", "256", "--force-r5"), flags: []string{"--encrypt", "--bits", "--force-R5"}, check: func(t *testing.T, r result) {
			equal(t, show(t, "r5.pdf"), 5, "r")
		}},
		{id: "encrypt-allow-insecure", args: add("insecure.pdf", "--bits", "256", "--user-password-file", pw, "--allow-insecure"), flags: []string{"--encrypt", "--user-password", "--bits", "--allow-insecure"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "password", "check", out("insecure.pdf"), "--password-file", pw), true, "password_correct")
		}},
		{id: "encrypt-weak", args: add("weak.pdf", "--bits", "40", "--allow-weak-crypto"), flags: []string{"--allow-weak-crypto", "--encrypt", "--bits"}, check: func(t *testing.T, r result) {
			equal(t, show(t, "weak.pdf"), 2, "r")
		}},
		{id: "static-aes-iv", args: add("iv1.pdf", "--bits", "128", "--use-aes", "y", "--static-id", "--static-aes-iv"), flags: []string{"--static-id", "--static-aes-iv", "--encrypt", "--bits", "--use-aes"}, check: func(t *testing.T, r result) {
			ok(t, dir, add("iv2.pdf", "--bits", "128", "--use-aes", "y", "--static-id", "--static-aes-iv")...)
			if read(t, out("iv1.pdf")) != read(t, out("iv2.pdf")) {
				t.Fatal("two runs gave other bytes")
			}
		}},
		{id: "decrypt", args: []string{"encryption", "remove", out("user.pdf"), "--password-file", pw, "-o", out("open.pdf")}, flags: []string{"--decrypt"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "encryption", "status", out("open.pdf")), false, "encrypted")
		}},
		{id: "copy-encryption", args: []string{"encryption", "copy", f["other.pdf"], "--from", out("owner.pdf"), "-o", out("copied.pdf")}, flags: []string{"--copy-encryption"}, check: func(t *testing.T, r result) {
			equal(t, show(t, "copied.pdf"), "owner", "supplied_password")
		}},
		{id: "copy-encryption-password", args: []string{"encryption", "copy", f["other.pdf"], "--from", out("user.pdf"), "--from-password-file", pw, "-o", out("copied2.pdf")}, flags: []string{"--copy-encryption", "--encryption-file-password"}, check: func(t *testing.T, r result) {
			equal(t, ok(t, dir, "password", "check", out("copied2.pdf"), "--password-file", pw), true, "password_correct")
		}},
	})
}
