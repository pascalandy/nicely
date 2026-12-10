package qpdf

import (
	"encoding/base64"
	"fmt"
	"testing"
)

func TestLiveJSONExport(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	ref := r.firstContent(t, pdf)
	got := liveDecode[struct {
		Version  int `json:"json_version"`
		Document fields
	}](t, r.qpdf(t, "json", "export", pdf, "--json-version=2", "--section=qpdf", liveObjectFlag(ref), "--stream-data=inline"))
	liveEqual(t, got.Version, 2)
	liveEqual(t, len(got.Document), 3)
	stream := liveSelectedStream(t, got.Document, ref)
	liveEqual(t, stream["data"], any(base64.StdEncoding.EncodeToString([]byte(liveDrawing)))) // job: json-export
}

func TestLiveJSONWrite(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	ref := r.firstContent(t, pdf)
	out := r.path("export.json")
	prefix := r.path("content")
	r.write(t, "json write", pdf, out, "--json-version=2", "--section=qpdf", liveObjectFlag(ref), "--stream-data=file", liveFlag("stream-prefix", prefix))
	doc := liveDecode[fields](t, liveReadFile(t, out))
	stream := liveSelectedStream(t, doc, ref)
	sidecar := fmt.Sprintf("%s-%d", prefix, ref.Object)
	liveEqual(t, stream["datafile"], any(sidecar))
	liveEqual(t, string(liveInflate(t, liveReadFile(t, sidecar))), liveDrawing) // job: json-write
}

func TestLiveJSONCreate(t *testing.T) {
	r := newLiveRun(t)
	_, out := r.fixture(t, nil)
	liveEqual(t, r.pageCount(t, out), 3) // job: json-create
}

func TestLiveJSONUpdate(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	doc := r.document(t, pdf)
	first := liveFields(t, liveList(t, doc["pages"])[0])
	ref := first["object"]
	objects := liveObjects(t, doc)
	page := livePDFObject(t, objects, ref)
	page["/MediaBox"] = []int{0, 0, 311, 200}
	update := r.jsonFile(t, "update.json", fields{fmt.Sprintf("obj:%v", ref): liveObject(page)})
	out := r.path("updated.pdf")
	r.write(t, "json update", pdf, out, liveFlag("json-file", update))
	liveEqual(t, livePageWidths(t, r.document(t, out))[0], 311) // job: json-update
	liveEqual(t, livePageWidths(t, r.document(t, pdf))[0], 100)
}

func liveSelectedStream(t *testing.T, doc fields, ref pdfRef) fields {
	t.Helper()
	objects := liveObjects(t, doc)
	liveEqual(t, len(objects), 1)
	obj := liveFields(t, objects[fmt.Sprintf("obj:%d %d R", ref.Object, ref.Generation)])
	return liveFields(t, obj["stream"])
}

func livePageWidths(t *testing.T, doc fields) []int {
	t.Helper()
	var widths []int
	for _, page := range livePageDicts(t, doc) {
		box := liveList(t, page["/MediaBox"])
		liveEqual(t, len(box), 4)
		width, ok := box[2].(float64)
		if !ok {
			t.Fatalf("invalid page width: %v", box)
		}
		widths = append(widths, int(width))
	}
	return widths
}
