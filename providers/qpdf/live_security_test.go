package qpdf

import (
	"bytes"
	"encoding/hex"
	"testing"
)

type liveEncryption struct {
	Encrypted    bool
	Revision     int
	StreamMethod string `json:"stream_method"`
	Hex          string `json:"encryption_hex"`
	Capabilities map[string]bool
}

func TestLiveEncrypt256(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("aes256.pdf")
	user, owner := r.passwords(t)
	r.write(t, "encrypt", pdf, out, "--bits=256", liveFlag("user-password-file", user),
		liveFlag("owner-password-file", owner), "--accessibility=y", "--annotate=n", "--assemble=n",
		"--extract=n", "--form=n", "--modify=none", "--modify-other=n", "--print=none",
		"--cleartext-metadata", "--allow-insecure")
	got := r.encryption(t, out, liveFlag("password-file", user))
	if !got.Encrypted || got.Revision != 6 || got.StreamMethod != "AESv3" || !hasRestriction(got.Capabilities, "extract for any purpose") { // job: encrypt-256
		t.Fatal("expected AES-256 with restricted extraction")
	}
}

func TestLiveEncryptEmptyOwnerPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("empty-owner.pdf")
	user, _ := r.passwords(t)
	owner := liveWriteFile(t, r.path("empty-owner-password"), []byte("\n"))
	userFlag, ownerFlag := liveFlag("user-password-file", user), liveFlag("owner-password-file", owner)
	r.fail(t, "USAGE_INVALID", 2, "encrypt", pdf, out, userFlag)
	problem := r.fail(t, "USAGE_INVALID", 2, "encrypt", pdf, out, "--bits=256", userFlag, ownerFlag)
	if !bytes.Contains([]byte(problem.Hint), []byte("--owner-password-file")) ||
		!bytes.Contains([]byte(problem.Hint), []byte("--allow-insecure")) {
		t.Fatalf("missing options in hint: %q", problem.Hint)
	}
	r.write(t, "encrypt", pdf, out, "--bits=256", userFlag, ownerFlag, "--allow-insecure")
	liveEqual(t, r.encryption(t, out, liveFlag("password-file", user)).StreamMethod, "AESv3")
}

func hasRestriction(capabilities map[string]bool, name string) bool {
	allowed, present := capabilities[name]
	return present && !allowed
}

func TestLiveEncrypt128AES(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("aes128.pdf")
	user, owner := r.passwords(t)
	r.write(t, "encrypt", pdf, out, "--bits=128", "--use-aes=y", "--force-v4",
		liveFlag("user-password-file", user), liveFlag("owner-password-file", owner))
	got := r.encryption(t, out, liveFlag("password-file", user))
	if !got.Encrypted || got.Revision != 4 || got.StreamMethod != "AESv2" { // job: encrypt-128-aes
		t.Fatal("expected 128-bit AES encryption")
	}
}

func TestLiveEncrypt40Weak(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("rc4.pdf")
	user, owner := r.passwords(t)
	r.write(t, "encrypt", pdf, out, "--bits=40", "--allow-weak-crypto",
		liveFlag("user-password-file", user), liveFlag("owner-password-file", owner))
	got := r.encryption(t, out, liveFlag("password-file", user))
	if !got.Encrypted || got.Revision != 2 { // job: encrypt-40-weak
		t.Fatal("expected 40-bit encryption revision")
	}
}

func TestLiveDecrypt(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	out := r.path("decrypted.pdf")
	r.write(t, "decrypt", pdf, out, liveFlag("password-file", password))
	got := r.check(t, out)
	if got.Encrypted == nil || *got.Encrypted { // job: decrypt
		t.Fatal("decryption did not produce an unencrypted PDF")
	}
	liveEqual(t, r.pageCount(t, out), 3)
}

func TestLiveRemoveRestrictions(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.signedFixture(t)
	out := r.path("unrestricted.pdf")
	before := r.document(t, pdf)
	liveEqual(t, liveSignatureFlags(t, before), any(float64(3)))
	if liveCatalog(t, before)["/Perms"] == nil {
		t.Fatal("fixture lacks signature permissions")
	}
	r.write(t, "remove-restrictions", pdf, out, "--force")
	after := r.document(t, out)
	if liveSignatureFlags(t, after) != float64(0) || liveCatalog(t, after)["/Perms"] != nil { // job: remove-restrictions
		t.Fatal("signature restrictions remain")
	}
}

func TestLiveCopyEncryption(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	source, password := r.lockedPDF(t, pdf)
	out := r.path("copied.pdf")
	r.write(t, "copy-encryption", pdf, out, liveFlag("source", source), liveFlag("source-password-file", password))
	got := r.encryption(t, out, liveFlag("password-file", password))
	if !got.Encrypted || got.Revision != 6 || r.pageCount(t, out, liveFlag("password-file", password)) != 3 { // job: copy-encryption
		t.Fatal("expected three pages encrypted with the source password")
	}
}

func TestLiveDeterministicIDWithEncryption(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	out := r.path("unused.pdf")
	t.Run("copy-encryption", func(t *testing.T) {
		problem := r.fail(t, "USAGE_INVALID", 2, "copy-encryption", pdf, out, liveFlag("source", pdf), "--deterministic-id")
		liveEqual(t, problem.Message, "Invalid value for deterministic-id.")
		liveEqual(t, problem.Hint, "Omit --deterministic-id when writing an encrypted PDF.")
	})
	t.Run("rewrite", func(t *testing.T) {
		locked, password := r.lockedPDF(t, pdf)
		problem := r.fail(t, "USAGE_INVALID", 2, "rewrite", locked, out, liveFlag("password-file", password), "--deterministic-id")
		liveEqual(t, problem.Message, "Invalid value for deterministic-id.")
		liveEqual(t, problem.Hint, "Omit --deterministic-id when writing an encrypted PDF.")
	})
}

func TestLiveLinearize(t *testing.T) {
	r := newLiveRun(t)
	out := r.linearPDF(t)
	got := r.check(t, out)
	if got.Linearized == nil || !*got.Linearized || r.pageCount(t, out) != 3 { // job: linearize
		t.Fatal("expected a valid linearized three-page PDF")
	}
}

func (r liveRun) passwords(t *testing.T) (string, string) {
	t.Helper()
	return liveWriteFile(t, r.path("user-password"), []byte("qpdf-fixture-user\r\nignored")),
		liveWriteFile(t, r.path("owner-password"), []byte("qpdf-fixture-owner\n"))
}

func (r liveRun) lockedPDF(t *testing.T, pdf string) (string, string) {
	t.Helper()
	user, owner := r.passwords(t)
	out := r.path("locked.pdf")
	r.write(t, "encrypt", pdf, out, "--bits=256", liveFlag("user-password-file", user), liveFlag("owner-password-file", owner))
	return out, user
}

func (r liveRun) encryption(t *testing.T, pdf string, flags ...string) liveEncryption {
	t.Helper()
	return liveDecode[liveEncryption](t, r.qpdf(t, append([]string{"inspect", "encryption", pdf}, flags...)...))
}

func (r liveRun) encryptionKey(t *testing.T, pdf, password string) string {
	t.Helper()
	got := r.encryption(t, pdf, "--include-encryption-hex", liveFlag("password-file", password))
	if _, err := hex.DecodeString(got.Hex); err != nil || got.Hex == "" {
		t.Fatal("encryption inspection did not return a hex key")
	}
	return got.Hex
}

func (r liveRun) signedFixture(t *testing.T) string {
	t.Helper()
	_, pdf := r.fixture(t, fields{
		"obj:1 0 R":  liveObject(fields{"/Type": "/Catalog", "/Pages": "2 0 R", "/AcroForm": "9 0 R", "/Perms": fields{"/DocMDP": "11 0 R"}}),
		"obj:9 0 R":  liveObject(fields{"/Fields": []string{"10 0 R"}, "/SigFlags": 3}),
		"obj:10 0 R": liveObject(fields{"/FT": "/Sig", "/T": "u:Approval", "/V": "11 0 R"}),
		"obj:11 0 R": liveObject(fields{"/Type": "/Sig", "/Contents": "b:00", "/ByteRange": []int{0, 1, 2, 1}}),
	})
	return pdf
}

func liveSignatureFlags(t *testing.T, doc fields) any {
	t.Helper()
	objects := liveObjects(t, doc)
	catalog := livePDFObject(t, objects, liveDict(t, objects, "trailer")["/Root"])
	form := livePDFObject(t, objects, catalog["/AcroForm"])
	return form["/SigFlags"]
}
