package qpdf

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLiveAttachments(t *testing.T) {
	l := newLive(t)
	rows := []map[string]string{{"file": l.path("payload.txt"), "key": "fixture", "filename": "fixture.txt", "description": "fixture attachment", "mimetype": "text/plain", "creationdate": "D:20260101000000Z", "moddate": "D:20260102000000Z"}}
	file := l.write("attached.pdf", "--attachments-file", l.jsonFile("attachments.json", rows))
	metadata := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--key", "attachments")
	var attachmentInfo struct {
		Document struct {
			Attachments map[string]struct {
				Description string `json:"description"`
				Name        string `json:"preferredname"`
				Streams     map[string]struct {
					Mime     string `json:"mimetype"`
					Created  string `json:"creationdate"`
					Modified string `json:"modificationdate"`
				} `json:"streams"`
			} `json:"attachments"`
		} `json:"document"`
	}
	if json.Unmarshal(metadata, &attachmentInfo) != nil {
		t.Fatal("invalid attachment metadata")
	}
	item := attachmentInfo.Document.Attachments["fixture"]
	if item.Description != "fixture attachment" || item.Name != "fixture.txt" || len(item.Streams) == 0 {
		t.Fatal("attachment metadata was lost")
	}
	for _, stream := range item.Streams {
		if stream.Mime != "text/plain" || stream.Created != "2026-01-01T00:00:00Z" || stream.Modified != "2026-01-02T00:00:00Z" {
			t.Fatalf("wrong attachment metadata %+v", stream)
		}
	}
	exportArgs := []string{"qpdf", "pdf", "write", "--input", file, "--output", l.path("attachments-export.json"), "--export-json", "--json-key", "attachments"}
	l.call(0, append(exportArgs, "--dry-run")...)
	l.call(0, exportArgs...)
	exportData, err := os.ReadFile(l.path("attachments-export.json"))
	if err != nil {
		t.Fatal(err)
	}
	var exported map[string]json.RawMessage
	if json.Unmarshal(exportData, &exported) != nil {
		t.Fatal("invalid attachment export")
	}
	if _, ok := exported["qpdf"]; ok {
		t.Fatal("export leaked the internal object lookup")
	}
	attachmentInfo.Document.Attachments = nil
	if json.Unmarshal(exported["attachments"], &attachmentInfo.Document.Attachments) != nil {
		t.Fatal("invalid exported attachments")
	}
	exportedItem, ok := attachmentInfo.Document.Attachments["fixture"]
	if !ok || len(exportedItem.Streams) == 0 {
		t.Fatal("missing exported attachment streams")
	}
	for _, stream := range exportedItem.Streams {
		if stream.Modified != "2026-01-02T00:00:00Z" {
			t.Fatal("export repeated the qpdf modification date bug")
		}
	}
	filteredArgs := []string{"qpdf", "pdf", "write", "--input", file, "--output", l.path("attachments-filtered.json"), "--export-json", "--json-key", "attachments", "--json-key", "qpdf", "--json-object", "trailer"}
	l.call(0, append(filteredArgs, "--dry-run")...)
	l.call(0, filteredArgs...)
	filteredData, err := os.ReadFile(l.path("attachments-filtered.json"))
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(filteredData, &exported) != nil {
		t.Fatal("invalid filtered attachment export")
	}
	var objectTable []json.RawMessage
	var selectedObjects map[string]json.RawMessage
	if json.Unmarshal(exported["qpdf"], &objectTable) != nil || len(objectTable) != 2 || json.Unmarshal(objectTable[1], &selectedObjects) != nil || len(selectedObjects) != 1 {
		t.Fatal("attachment export ignored the object filter")
	}
	if _, ok := selectedObjects["trailer"]; !ok {
		t.Fatal("attachment export omitted the selected trailer")
	}
	data := l.call(0, "qpdf", "attachment", "list", "--input", file)
	if !bytes.Contains(data, []byte("fixture")) {
		t.Fatalf("attachment missing %s", data)
	}
	args := []string{"qpdf", "attachment", "extract", "--input", file, "--key", "fixture", "--output", l.path("extracted.txt")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	body, err := os.ReadFile(l.path("extracted.txt"))
	if err != nil || string(body) != "ncly-qpdf attachment\n" {
		t.Fatalf("bad attachment %q %v", body, err)
	}
	t.Run("unchanged-extraction", func(t *testing.T) {
		nested := l
		nested.t = t
		data := nested.call(0, append(args, "--force")...)
		var result struct {
			Changed *bool `json:"changed"`
		}
		if json.Unmarshal(data, &result) != nil || result.Changed == nil || *result.Changed {
			t.Fatalf("identical attachment was changed %s", data)
		}
	})
	t.Run("missing-output-parent", func(t *testing.T) {
		nested := l
		nested.t = t
		words := []string{"qpdf", "attachment", "extract", "--input", file, "--key", "fixture", "--output", l.path("missing/extracted.txt")}
		for _, dry := range []bool{true, false} {
			call := append([]string{}, words...)
			if dry {
				call = append(call, "--dry-run")
			}
			raw := nested.call(2, call...)
			lines := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
			var answer struct {
				Errors []struct {
					Code string `json:"code"`
				} `json:"errors"`
			}
			if json.Unmarshal(lines[len(lines)-1], &answer) != nil || len(answer.Errors) != 1 || answer.Errors[0].Code != "USAGE_INVALID" {
				t.Fatalf("missing parent: %s", raw)
			}
		}
	})
	copied := l.write("copied.pdf", "--copy-attachments-from", file, "--prefix", "copy-")
	if !bytes.Contains(l.call(0, "qpdf", "attachment", "list", "--input", copied), []byte("copy-fixture")) {
		t.Fatal("attachment copy or prefix was lost")
	}
	args = []string{"qpdf", "pdf", "write", "--input", file, "--output", l.path("removed.pdf"), "--remove-attachment", "fixture", "--force"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	listed := l.call(0, "qpdf", "attachment", "list", "--input", l.path("removed.pdf"))
	if len(bytes.TrimSpace(listed)) != 0 {
		t.Fatalf("attachment retained %s", listed)
	}
	rows[0]["file"] = l.file("replacement.txt", []byte("replacement\n"))
	l.jsonFile("attachments.json", rows)
	args = []string{"qpdf", "pdf", "write", "--input", file, "--output", l.path("replaced.pdf"), "--attachments-file", l.path("attachments.json"), "--replace", "--force"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.call(0, "qpdf", "attachment", "extract", "--input", l.path("replaced.pdf"), "--key", "fixture", "--output", l.path("replacement-out.txt"))
	got, err := os.ReadFile(l.path("replacement-out.txt"))
	if err != nil || string(got) != "replacement\n" {
		t.Fatal("attachment replacement was lost")
	}
}

func TestLivePagesAndLayers(t *testing.T) {
	l := newLive(t)
	source := l.path("source.pdf")
	pages := l.jsonFile("pages.json", []map[string]string{{"file": source, "range": "z-1"}, {"file": source, "range": "1,3", "password_file": l.path("user.txt")}})
	args := []string{"qpdf", "pdf", "write", "--empty", "--pages-file", pages, "--collate", "1", "--output", l.path("merged.pdf")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("merged.pdf"), 5)
	rotations, _ := pdfStructure(l, l.path("merged.pdf"))
	if !slices.Equal(rotations, []int{0, 90, 0, 0, 90}) {
		t.Fatalf("wrong page selection or collate order %v", rotations)
	}
	for _, kind := range []string{"overlay", "underlay"} {
		layers := l.jsonFile(kind+".json", []map[string]string{{"file": source, "from": "1", "to": "1-z", "repeat": "1", "password_file": l.path("user.txt")}})
		file := l.write(kind+".pdf", "--"+kind+"-file", layers)
		l.count(file, 3)
		_, forms := pdfStructure(l, file)
		if forms < 2 {
			t.Fatal("layer did not add a form XObject")
		}
	}
	file := l.write("labels.pdf", "--label", "1:r", "--label", "3:D", "--rotate", "+90:1-z")
	l.count(file, 3)
	rotations, _ = pdfStructure(l, file)
	if !slices.Equal(rotations, []int{180, 90, 90}) {
		t.Fatalf("rotation was lost %v", rotations)
	}
	labelData := l.call(0, "qpdf", "pdf", "inspect", "--input", file, "--key", "pagelabels")
	var labels struct {
		Document struct {
			Labels []struct {
				Index int `json:"index"`
				Label struct {
					Style string `json:"/S"`
				} `json:"label"`
			} `json:"pagelabels"`
		} `json:"document"`
	}
	if json.Unmarshal(labelData, &labels) != nil || len(labels.Document.Labels) != 2 || labels.Document.Labels[0].Index != 0 || labels.Document.Labels[0].Label.Style != "/r" || labels.Document.Labels[1].Index != 2 || labels.Document.Labels[1].Label.Style != "/D" {
		t.Fatal("page labels were lost")
	}
	args = []string{"qpdf", "pdf", "write", "--input", source, "--output-dir", l.path("split"), "--split-pages", "1"}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	files, err := filepath.Glob(l.path("split/*.pdf"))
	if err != nil || len(files) != 3 {
		t.Fatalf("split result %v %v", files, err)
	}
	for _, file := range files {
		l.count(file, 1)
	}
}

func pdfStructure(l live, file string) ([]int, int) {
	l.t.Helper()
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", file)
	var doc struct {
		Document struct {
			Pages []struct {
				Object string `json:"object"`
			} `json:"pages"`
			Objects []json.RawMessage `json:"qpdf"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &doc) != nil || len(doc.Document.Objects) != 2 {
		l.t.Fatal("invalid qpdf object table")
	}
	var objects map[string]struct {
		Value  map[string]json.RawMessage `json:"value"`
		Stream *struct {
			Dict map[string]json.RawMessage `json:"dict"`
		} `json:"stream"`
	}
	if json.Unmarshal(doc.Document.Objects[1], &objects) != nil {
		l.t.Fatal("invalid PDF objects")
	}
	angles := []int{}
	forms := 0
	for _, page := range doc.Document.Pages {
		angle := 0
		if raw, ok := objects["obj:"+page.Object].Value["/Rotate"]; ok {
			if json.Unmarshal(raw, &angle) != nil {
				l.t.Fatal("invalid rotation")
			}
		}
		angles = append(angles, angle)
	}
	for _, object := range objects {
		var subtype string
		if object.Stream == nil {
			continue
		}
		if raw, ok := object.Stream.Dict["/Subtype"]; ok {
			if json.Unmarshal(raw, &subtype) == nil && subtype == "/Form" {
				forms++
			}
		}
	}
	return angles, forms
}
