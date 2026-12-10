package qpdf

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLivePagesAndLayers(t *testing.T) {
	l := newLive(t)
	source := l.path("source.pdf")
	protected := l.write("protected-pages.pdf", "--encrypt", "--user-password-file", l.path("user.txt"), "--owner-password-file", l.path("owner.txt"))
	pages := l.jsonFile("pages.json", []map[string]string{{"file": source, "range": "z-1"}, {"file": protected, "range": "1,3", "password_file": l.path("user.txt")}})
	args := []string{"qpdf", "pdf", "write", "--empty", "--pages-file", pages, "--collate", "1", "--output", l.path("merged.pdf")}
	l.call(0, append(args, "--dry-run")...)
	l.call(0, args...)
	l.count(l.path("merged.pdf"), 5)
	rotations, _ := pdfStructure(l, l.path("merged.pdf"))
	if !slices.Equal(rotations, []int{0, 90, 0, 0, 90}) {
		t.Fatalf("wrong page selection or collate order %v", rotations)
	}
	for _, kind := range []string{"overlay", "underlay"} {
		layers := l.jsonFile(kind+".json", []map[string]string{{"file": protected, "from": "1", "to": "1-z", "repeat": "1", "password_file": l.path("user.txt")}})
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
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatal("grouped PDF permissions are not private")
		}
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
		Value  json.RawMessage `json:"value"`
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
		var dictionary map[string]json.RawMessage
		if json.Unmarshal(objects["obj:"+page.Object].Value, &dictionary) != nil {
			l.t.Fatal("invalid page dictionary")
		}
		if raw, ok := dictionary["/Rotate"]; ok {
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
