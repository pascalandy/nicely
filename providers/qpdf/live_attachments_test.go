package qpdf

import (
	"bytes"
	"fmt"
	"testing"
)

const liveAttachmentID = "report"

func TestLiveAttachmentList(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), "line\n break -> name")
	got := r.attachmentList(t, pdf)
	liveEqual(t, len(got), 1)
	if got[0].ID != "line\n break -> name" || got[0].Ref.Object <= 0 { // job: attachment-list
		t.Fatalf("unexpected attachment: %+v", got[0])
	}
}

func TestLiveAttachmentListVerbose(t *testing.T) {
	r := newLiveRun(t)
	pdf, out := r.pdf(t), r.path("verbose.pdf")
	file := liveWriteFile(t, r.path("attachment.txt"), []byte("something"))
	const name, description = "Report\nJanuary.txt", "Monthly report\nJanuary"
	r.write(t, "attachment add", pdf, out, liveFlag("file", file), "--attachment-id=report",
		liveFlag("filename", name), liveFlag("description", description), "--mimetype=text/plain",
		"--creation-date=D:20250102030405Z", "--mod-date=D:20251112131415Z")
	got := r.attachmentList(t, out, "--qpdf-verbose")
	liveEqual(t, len(got), 1)
	entry := got[0]
	liveEqual(t, entry.ID, "report")
	liveEqual(t, entry.Description, description)
	liveEqual(t, entry.PreferredName, name)
	liveEqual(t, entry.Names["/F"], name)
	liveEqual(t, len(entry.Streams), 2)
	for _, stream := range entry.Streams {
		liveEqual(t, stream.Ref, entry.Ref)
		liveEqual(t, stream.MimeType, "text/plain")
		liveEqual(t, stream.CreationDate, "D:20250102030405Z")
		liveEqual(t, stream.ModDate, "D:20251112131415Z")
		liveEqual(t, stream.Checksum, "437b930db84b8079c2dd804a71936b5f") // job: attachment-list-verbose
	}
}

func TestLiveAttachmentExport(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), liveAttachmentID)
	liveAssertAttachment(t, r, pdf, liveAttachmentID, livePayload()) // job: attachment-export
}

func TestLiveAttachmentAdd(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), liveAttachmentID)
	data := []byte{42, 0, 255, 10}
	file := liveWriteFile(t, r.path("replacement.bin"), data)
	out := r.path("replaced.pdf")
	r.write(t, "attachment add", pdf, out, liveFlag("file", file), "--attachment-id=report",
		"--filename=revised.bin", "--description=Updated report", "--mimetype=application/octet-stream",
		"--creation-date=D:20260102030405Z", "--mod-date=D:20260203040506Z", "--replace-existing", "--force")
	liveAssertAttachment(t, r, out, liveAttachmentID, data)
	doc := r.document(t, out, "--section=attachments", "--section=qpdf")
	attachments := liveFields(t, doc["attachments"])
	item := liveFields(t, attachments[liveAttachmentID])
	liveEqual(t, item["description"], any("Updated report"))
	liveEqual(t, item["preferredname"], any("revised.bin"))
	streams := liveFields(t, item["streams"])
	liveEqual(t, liveFields(t, streams["/F"])["mimetype"], any("application/octet-stream"))
	objects := liveObjects(t, doc)
	embedded := liveFields(t, objects[fmt.Sprintf("obj:%v", item["preferredcontents"])])
	stream := liveFields(t, embedded["stream"])
	params := liveFields(t, liveFields(t, stream["dict"])["/Params"])
	liveEqual(t, params["/CreationDate"], any("u:D:20260102030405Z"))
	liveEqual(t, params["/ModDate"], any("u:D:20260203040506Z")) // job: attachment-add
}

func TestLiveAttachmentCopy(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	source := r.attachedPDF(t, pdf, liveAttachmentID)
	out := r.path("copied.pdf")
	r.write(t, "attachment copy", pdf, out, liveFlag("source", source), "--prefix=copy-")
	liveAssertAttachment(t, r, out, "copy-"+liveAttachmentID, livePayload()) // job: attachment-copy
}

func TestLiveAttachmentCopyPassword(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	source, password := r.lockedPDF(t, r.attachedPDF(t, pdf, liveAttachmentID))
	out := r.path("copied.pdf")
	r.fail(t, "QPDF_INVALID_PASSWORD", 2, "attachment", "copy", pdf, out, liveFlag("source", source))
	r.write(t, "attachment copy", pdf, out, liveFlag("source", source),
		liveFlag("source-password-file", password), "--prefix=copy-")
	liveAssertAttachment(t, r, out, "copy-"+liveAttachmentID, livePayload()) // job: attachment-copy-password
}

func TestLiveAttachmentRemove(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), liveAttachmentID)
	out := r.path("removed.pdf")
	r.write(t, "attachment remove", pdf, out, liveFlag("attachment-id", liveAttachmentID), "--force")
	liveEqual(t, len(r.attachmentList(t, out)), 0) // job: attachment-remove
}

func livePayload() []byte {
	return []byte{0, 1, 255, 10, 0, 32}
}

func (r liveRun) attachedPDF(t *testing.T, pdf, id string) string {
	t.Helper()
	file := liveWriteFile(t, r.path("attachment.bin"), livePayload())
	out := r.path("attached.pdf")
	r.write(t, "attachment add", pdf, out, liveFlag("file", file), liveFlag("attachment-id", id))
	return out
}

type liveAttachment struct {
	ID            string            `json:"attachment_id"`
	Ref           pdfRef            `json:"ref"`
	Description   string            `json:"description"`
	PreferredName string            `json:"preferred_name"`
	Names         map[string]string `json:"names"`
	Streams       map[string]struct {
		Ref          pdfRef `json:"ref"`
		CreationDate string `json:"creation_date"`
		ModDate      string `json:"mod_date"`
		MimeType     string `json:"mime_type"`
		Checksum     string `json:"checksum"`
	} `json:"streams"`
}

func (r liveRun) attachmentList(t *testing.T, pdf string, flags ...string) []liveAttachment {
	t.Helper()
	got := liveDecode[struct{ Attachments []liveAttachment }](t, r.qpdf(t, append([]string{"attachment", "list", pdf}, flags...)...))
	return got.Attachments
}

func liveAssertAttachment(t *testing.T, r liveRun, pdf, key string, want []byte) {
	t.Helper()
	out := r.path("export.bin")
	got := liveDecode[struct {
		ID     string `json:"attachment_id"`
		Output string
		Bytes  int
	}](t, r.qpdf(t, "attachment", "export", pdf, out, liveFlag("attachment-id", key)))
	if got.ID != key || got.Output != out || got.Bytes != len(want) {
		t.Fatalf("unexpected attachment export: %+v", got)
	}
	data := liveReadFile(t, out)
	if !bytes.Equal(data, want) {
		t.Fatalf("exported attachment = %v, want %v", data, want)
	}
}

func TestLiveAttachmentCopyKeyConflict(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.attachedPDF(t, r.pdf(t), liveAttachmentID)
	source := r.path("copy-source.pdf")
	r.write(t, "rewrite", pdf, source)
	out := r.path("copied.pdf")
	problem := r.fail(t, "USAGE_INVALID", 2, "attachment", "copy", pdf, out, liveFlag("source", source))
	liveAssertFragment(t, problem.Hint, "--prefix")
}

func TestLiveAttachmentAddInvalidMIMEType(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	file := liveWriteFile(t, r.path("attachment.bin"), livePayload())
	for _, value := range []string{"foo", "/plain", "text/", "text/plain/extra", "text /plain", "text/\x7fplain"} {
		problem := r.fail(t, "USAGE_INVALID", 2, "attachment", "add", pdf, r.path("unused.pdf"),
			liveFlag("file", file), liveFlag("mimetype", value))
		liveAssertFragment(t, problem.Hint, "--mimetype as type/subtype")
	}
}
