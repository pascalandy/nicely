package qpdf

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
)

const liveDrawing = "1 0 0 rg\n0 0 10 10 re f\nq 10 0 0 10 0 0 cm /Im0 Do Q\n"

func (r liveRun) fixture(t *testing.T, extras fields) (string, string) {
	t.Helper()
	objects := fields{
		"obj:1 0 R": liveObject(fields{"/Type": "/Catalog", "/Pages": "2 0 R"}),
		"obj:2 0 R": liveObject(fields{"/Type": "/Pages", "/Count": 3, "/Kids": []string{"3 0 R", "4 0 R", "5 0 R"}}),
		"obj:6 0 R": liveStream(fields{}, []byte(liveDrawing)),
		"obj:7 0 R": liveStream(fields{
			"/Type": "/XObject", "/Subtype": "/Image", "/Width": 2, "/Height": 2,
			"/ColorSpace": "/DeviceGray", "/BitsPerComponent": 8,
		}, []byte{0, 50, 100, 255}),
		"obj:8 0 R": liveStream(fields{}, []byte("0 0 1 rg\n0 0 5 5 re f\n")),
		"trailer":   liveObject(fields{"/Root": "1 0 R"}),
	}
	for i, width := range []int{100, 120, 140} {
		page := fields{"/Type": "/Page", "/Parent": "2 0 R", "/MediaBox": []int{0, 0, width, 200}, "/Resources": fields{}}
		if i == 0 {
			page["/Contents"] = []string{"6 0 R", "8 0 R"}
			page["/Resources"] = fields{"/XObject": fields{"/Im0": "7 0 R"}}
		}
		objects[fmt.Sprintf("obj:%d 0 R", i+3)] = liveObject(page)
	}
	for key, value := range extras {
		objects[key] = value
	}
	trailer := liveDict(t, objects, "trailer")
	trailer["/Size"] = len(objects)
	src := r.jsonFile(t, "fixture.json", objects)
	pdf := r.path("fixture.pdf")
	r.write(t, "json create", src, pdf)
	return src, pdf
}

func (r liveRun) pdf(t *testing.T) string {
	t.Helper()
	_, pdf := r.fixture(t, nil)
	return pdf
}

func (r liveRun) jsonFile(t *testing.T, name string, objects fields) string {
	t.Helper()
	raw, err := json.Marshal(fields{"qpdf": []fields{{"jsonversion": 2, "pdfversion": "1.7"}, objects}})
	if err != nil {
		t.Fatal(err)
	}
	return liveWriteFile(t, r.path(name), raw)
}

func liveObject(value fields) fields {
	return fields{"value": value}
}

func liveStream(dict fields, data []byte) fields {
	return fields{"stream": fields{"dict": dict, "data": base64.StdEncoding.EncodeToString(data)}}
}

func liveFields(t *testing.T, value any) fields {
	t.Helper()
	got, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected a JSON object, got %v", value)
	}
	return got
}

func liveList(t *testing.T, value any) []any {
	t.Helper()
	got, ok := value.([]any)
	if !ok {
		t.Fatalf("expected a JSON array, got %v", value)
	}
	return got
}

func liveObjects(t *testing.T, doc fields) fields {
	t.Helper()
	parts := liveList(t, doc["qpdf"])
	liveEqual(t, len(parts), 2)
	return liveFields(t, parts[1])
}

func liveDict(t *testing.T, objects fields, name string) fields {
	t.Helper()
	return liveFields(t, liveFields(t, objects[name])["value"])
}

func livePDFObject(t *testing.T, objects fields, ref any) fields {
	t.Helper()
	return liveDict(t, objects, fmt.Sprintf("obj:%v", ref))
}

func livePageDicts(t *testing.T, doc fields) []fields {
	t.Helper()
	objects := liveObjects(t, doc)
	pages := liveList(t, doc["pages"])
	pageDicts := make([]fields, 0, len(pages))
	for _, page := range pages {
		pageDicts = append(pageDicts, livePDFObject(t, objects, liveFields(t, page)["object"]))
	}
	return pageDicts
}

func liveObjectFlag(ref pdfRef) string {
	return "--object=" + strconv.Itoa(ref.Object) + "," + strconv.Itoa(ref.Generation)
}

func (r liveRun) sourceSpec(t *testing.T, file, pageRange, password string) string {
	t.Helper()
	data, err := json.Marshal(sourceSpec{File: file, Range: pageRange, PasswordFile: password})
	if err != nil {
		t.Fatal(err)
	}
	return liveFlag("source-spec", string(data))
}

func liveRefArgument(t *testing.T, ref string) string {
	t.Helper()
	parts := strings.Fields(ref)
	if len(parts) != 3 || parts[2] != "R" {
		t.Fatalf("invalid PDF reference: %q", ref)
	}
	return parts[0] + "," + parts[1]
}
