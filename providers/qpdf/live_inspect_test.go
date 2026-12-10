package qpdf

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"io"
	"testing"
)

func TestLiveCheck(t *testing.T) {
	r := newLiveRun(t)
	got := r.check(t, r.pdf(t))
	if len(got.Warnings) != 0 || got.Version != "1.7" || got.Encrypted == nil || *got.Encrypted || got.Linearized == nil || *got.Linearized { // job: check
		t.Fatalf("unexpected PDF check: %+v", got)
	}
}

func TestLiveInspectEncrypted(t *testing.T) {
	r := newLiveRun(t)
	plain := r.pdf(t)
	pdf, _ := r.lockedPDF(t, plain)
	type encryptedProbe struct{ Encrypted *bool }
	got := liveDecode[encryptedProbe](t, r.qpdf(t, "inspect", "encrypted", pdf))
	if got.Encrypted == nil || !*got.Encrypted { // job: inspect-encrypted
		t.Fatal("expected the password-protected PDF to be encrypted")
	}
	control := liveDecode[encryptedProbe](t, r.qpdf(t, "inspect", "encrypted", plain))
	if control.Encrypted == nil || *control.Encrypted {
		t.Fatal("expected the original PDF to be unencrypted")
	}
}

type livePasswordProbe struct {
	Encrypted bool
	Required  *bool `json:"password_required"`
	Valid     *bool `json:"password_valid"`
}

func TestLiveInspectPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	required := liveDecode[livePasswordProbe](t, r.qpdf(t, "inspect", "password", pdf))
	if !required.Encrypted || required.Required == nil || !*required.Required || required.Valid == nil || *required.Valid {
		t.Fatalf("expected the encrypted PDF to report that it requires a password: %+v", required)
	}
	got := liveDecode[livePasswordProbe](t, r.qpdf(t, "inspect", "password", pdf, liveFlag("password-file", password)))
	if !got.Encrypted || got.Valid == nil || !*got.Valid || got.Required == nil || *got.Required { // job: inspect-password
		t.Fatalf("expected a valid password for the encrypted fixture: %+v", got)
	}
}

func TestLiveInspectDamagedUnencrypted(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.damagedXrefPDF(t, r.pdf(t))
	got := liveDecode[struct{ Encrypted *bool }](t, r.qpdf(t, "inspect", "encrypted", pdf))
	if got.Encrypted == nil || *got.Encrypted {
		t.Fatalf("expected a recovered PDF to be unencrypted: %+v", got)
	}
}

func TestLiveInspectDamagedPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	damaged := r.damagedXrefPDF(t, pdf)
	got := liveDecode[livePasswordProbe](t, r.qpdf(t, "inspect", "password", damaged, liveFlag("password-file", password)))
	if got.Valid == nil || !*got.Valid {
		t.Fatalf("expected a valid password for the recovered PDF: %+v", got)
	}
}

func TestLiveInspectEncryption(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	got := r.encryption(t, pdf, liveFlag("password-file", password))
	if !got.Encrypted || got.Revision != 6 || got.StreamMethod != "AESv3" || got.Hex != "" { // job: inspect-encryption
		t.Fatal("expected AES-256 details without disclosure of the encryption key")
	}
}

func TestLiveInspectEncryptionHex(t *testing.T) {
	r := newLiveRun(t)
	pdf, password := r.lockedPDF(t, r.pdf(t))
	key := r.encryptionKey(t, pdf, password)
	liveEqual(t, len(key), 64) // job: inspect-encryption-hex
}

func TestLiveInspectLinearizationCheck(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.linearPDF(t)
	got := liveDecode[struct{ Linearized, Valid bool }](t, r.qpdf(t, "inspect", "linearization", pdf))
	if !got.Linearized || !got.Valid { // job: inspect-linearization-check
		t.Fatalf("expected valid linearization: %+v", got)
	}
}

func TestLiveInspectLinearizationShow(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.linearPDF(t)
	got := liveDecode[struct{ Details string }](t, r.qpdf(t, "inspect", "linearization", pdf, "--details"))
	if !bytes.Contains([]byte(got.Details), []byte("first_page_object:")) || !bytes.Contains([]byte(got.Details), []byte("npages: 3")) { // job: inspect-linearization-show
		t.Fatalf("expected three-page hint data: %q", got.Details)
	}
}

func TestLiveInspectPageCount(t *testing.T) {
	r := newLiveRun(t)
	liveEqual(t, r.pageCount(t, r.pdf(t)), 3) // job: inspect-page-count
}

func TestLiveInspectPages(t *testing.T) {
	r := newLiveRun(t)
	got := r.inspectPages(t, r.pdf(t))
	liveEqual(t, len(got), 3)
	if got[0].Ref.Object == 0 || got[0].Number != 1 || len(got[0].Contents) != 2 || got[2].Number != 3 { // job: inspect-pages
		t.Fatalf("unexpected pages: %+v", got)
	}
}

func TestLiveInspectPagesImages(t *testing.T) {
	r := newLiveRun(t)
	got := r.inspectPages(t, r.pdf(t), "--with-images")
	liveEqual(t, len(got), 3)
	liveEqual(t, len(got[0].Images), 1)
	img := got[0].Images[0]
	if img.Name != "/Im0" || img.Width != 2 || img.Height != 2 || img.Ref.Object == 0 { // job: inspect-pages-images
		t.Fatalf("unexpected image: %+v", img)
	}
}

func TestLiveInspectObject(t *testing.T) {
	r := newLiveRun(t)
	data := r.inspectObject(t, r.pdf(t), "--object=trailer")
	if !bytes.Contains(data, []byte("/Root")) || !bytes.Contains(data, []byte("/Size")) { // job: inspect-object
		t.Fatalf("unexpected trailer: %q", data)
	}
}

func TestLiveInspectObjectRaw(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	ref := r.firstContent(t, pdf)
	raw := r.inspectObject(t, pdf, liveObjectFlag(ref), "--stream-data=raw")
	liveEqual(t, string(liveInflate(t, raw)), liveDrawing) // job: inspect-object-raw
}

func liveInflate(t *testing.T, raw []byte) []byte {
	t.Helper()
	reader, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("expected raw Flate stream: %v", err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestLiveInspectObjectFiltered(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	ref := r.firstContent(t, pdf)
	data := r.inspectObject(t, pdf, liveObjectFlag(ref), "--stream-data=filtered")
	liveEqual(t, string(data), liveDrawing) // job: inspect-object-filtered
}

func TestLiveInspectXref(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	got := liveDecode[struct{ Entries []xrefEntry }](t, r.qpdf(t, "inspect", "xref", pdf))
	liveEqual(t, len(got.Entries), 8)
	first := got.Entries[0]
	data := liveReadFile(t, pdf)
	if first.Ref.Object != 1 || first.Compressed || first.Offset < 1 || first.Offset >= int64(len(data)) ||
		!bytes.HasPrefix(data[first.Offset:], []byte("1 0 obj")) { // job: inspect-xref
		t.Fatalf("first xref entry does not locate object 1: %+v", first)
	}
}

func (r liveRun) linearPDF(t *testing.T) string {
	t.Helper()
	out := r.path("linear.pdf")
	r.write(t, "linearize", r.pdf(t), out)
	return out
}

func (r liveRun) inspectPages(t *testing.T, pdf string, flags ...string) []pdfPage {
	t.Helper()
	return liveDecode[struct{ Pages []pdfPage }](t, r.qpdf(t, append([]string{"inspect", "pages", pdf}, flags...)...)).Pages
}

func (r liveRun) firstContent(t *testing.T, pdf string) pdfRef {
	t.Helper()
	pages := r.inspectPages(t, pdf)
	if len(pages) == 0 || len(pages[0].Contents) == 0 {
		t.Fatal("fixture lacks its page content")
	}
	return pages[0].Contents[0]
}

func (r liveRun) inspectObject(t *testing.T, pdf string, flags ...string) []byte {
	t.Helper()
	got := liveDecode[struct {
		Data string `json:"data_base64"`
	}](t, r.qpdf(t, append([]string{"inspect", "object", pdf}, flags...)...))
	data, err := base64.StdEncoding.DecodeString(got.Data)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLiveInspectEncryptionRejectsInvalidPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf, _ := r.lockedPDF(t, r.pdf(t))
	wrong := liveWriteFile(t, r.path("wrong-password"), []byte("incorrect\n"))
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "inspect", "encryption", pdf)
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "inspect", "encryption", pdf, liveFlag("password-file", wrong))
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "inspect", "encryption", pdf, "--include-encryption-hex")
}
