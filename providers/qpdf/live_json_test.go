package qpdf

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"slices"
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

func TestLiveJSONWriteSections(t *testing.T) {
	r := newLiveRun(t)
	out, stderr, exit := r.invoke(t, false, "describe", "qpdf", "json", "write")
	if exit != 0 {
		t.Fatalf("describe exited %d: %s %s", exit, out, stderr)
	}
	got := liveDecode[struct {
		Commands []struct {
			Flags []struct {
				Name   string
				Values []any
			}
		}
	}](t, out)
	liveEqual(t, len(got.Commands), 1)
	var sections []any
	for _, flag := range got.Commands[0].Flags {
		if flag.Name == "section" {
			sections = flag.Values
		}
	}
	if len(sections) == 0 || slices.Contains(sections, "objects") || slices.Contains(sections, "objectinfo") {
		t.Errorf("unexpected JSON write sections: %v", sections)
	}
	problem := r.fail(t, "USAGE_INVALID", 2, "json", "write", r.pdf(t), r.path("unused.json"), "--section=objects")
	if bytes.Contains([]byte(problem.Hint), []byte("version 1")) {
		t.Fatalf("JSON write suggested unsupported version 1: %q", problem.Hint)
	}
}

func TestLiveJSONWriteRejectsInputCollision(t *testing.T) {
	r := newLiveRun(t)
	original := liveReadFile(t, r.pdf(t))
	input := liveWriteFile(t, r.path("side-6"), original)
	r.fail(t, "USAGE_INVALID", 2, "json", "write", input, "out.json", "--stream-data=file", "--stream-prefix=side", "--force")
	if !bytes.Equal(liveReadFile(t, input), original) {
		t.Fatal("JSON stream sidecar changed its input")
	}
}

func TestLiveJSONExportSchema(t *testing.T) {
	r := newLiveRun(t)
	got := liveDecode[struct {
		Version  int `json:"json_version"`
		Document fields
	}](t, r.qpdf(t, "json", "export", r.pdf(t), "--test-json-schema"))
	liveEqual(t, got.Version, 2)
	liveEqual(t, got.Document["version"], any(float64(2)))
	liveEqual(t, len(liveList(t, got.Document["pages"])), 3) // job: json-test-schema
}

func TestLiveJSONDecodeLevel(t *testing.T) {
	r := newLiveRun(t)
	pdf := r.pdf(t)
	ref := r.firstContent(t, pdf)
	for _, level := range []string{"none", "all"} {
		flags := []string{"--section=qpdf", liveObjectFlag(ref), "--stream-data=inline", liveFlag("decode-level", level)}
		export := r.document(t, pdf, flags...)
		liveEqual(t, liveFields(t, export["parameters"])["decodelevel"], any(level))
		liveAssertDecodedStream(t, export, ref, level) // job: json-export-decode-level
		out := r.path(level + ".json")
		r.write(t, "json write", pdf, out, flags...)
		written := liveDecode[fields](t, liveReadFile(t, out))
		liveAssertDecodedStream(t, written, ref, level) // job: json-write-decode-level
	}
}

func liveAssertDecodedStream(t *testing.T, doc fields, ref pdfRef, level string) {
	t.Helper()
	stream := liveSelectedStream(t, doc, ref)
	data, ok := stream["data"].(string)
	if !ok {
		t.Fatalf("missing inline content: %v", stream)
	}
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	filter := liveFields(t, stream["dict"])["/Filter"]
	if level == "none" {
		liveEqual(t, filter, any("/FlateDecode"))
		raw = liveInflate(t, raw)
	} else {
		liveEqual(t, filter, nil)
	}
	liveEqual(t, string(raw), liveDrawing)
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
