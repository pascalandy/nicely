package qpdf

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestLiveLayerPlacement(t *testing.T) {
	l := newLive(t)
	source := l.file("colors.pdf", buildPDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 6 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 7 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources << >> /Contents 8 0 R >>",
		pdfStream("1 0 0 rg\n", ""), pdfStream("0 1 0 rg\n", ""), pdfStream("0 0 1 rg\n", ""),
	}))
	for _, kind := range []string{"overlay", "underlay"} {
		rows := l.jsonFile(kind+"-placement.json", []map[string]string{{"file": source, "from": "2", "to": "2-3", "repeat": "3"}})
		output := l.write(kind+"-placement.pdf", "--"+kind+"-file", rows)
		colors, positions := layerPlacement(l, output)
		if !slices.Equal(colors, []string{"", "green", "blue"}) {
			t.Fatalf("from/to/repeat placed the wrong source pages: %v", colors)
		}
		if (kind == "overlay" && positions[1] != 1) || (kind == "underlay" && positions[1] != -1) {
			t.Fatalf("%s has the wrong draw order: %v", kind, positions)
		}
	}
}

func layerPlacement(l live, file string) ([]string, []int) {
	l.t.Helper()
	data := l.call(0, "qpdf", "pdf", "inspect", "--input", file)
	var answer struct {
		Document struct {
			Pages []struct {
				Object   string   `json:"object"`
				Contents []string `json:"contents"`
			} `json:"pages"`
			Objects []json.RawMessage `json:"qpdf"`
		} `json:"document"`
	}
	if json.Unmarshal(data, &answer) != nil || len(answer.Document.Objects) != 2 {
		l.t.Fatal("invalid layer object table")
	}
	var objects map[string]struct {
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal(answer.Document.Objects[1], &objects) != nil {
		l.t.Fatal("invalid layer objects")
	}
	colors := []string{}
	positions := []int{}
	for _, page := range answer.Document.Pages {
		var dict struct {
			Resources struct {
				XObjects map[string]string `json:"/XObject"`
			} `json:"/Resources"`
		}
		if json.Unmarshal(objects["obj:"+page.Object].Value, &dict) != nil {
			l.t.Fatal("invalid page resources")
		}
		content := ""
		for _, ref := range page.Contents {
			content += string(l.call(0, "qpdf", "pdf", "object", "--input", file, "--object", strings.Fields(ref)[0], "--stream", "filtered"))
		}
		color := ""
		colorPos, otherPos := -1, -1
		for name, ref := range dict.Resources.XObjects {
			stream := string(l.call(0, "qpdf", "pdf", "object", "--input", file, "--object", strings.Fields(ref)[0], "--stream", "filtered"))
			found := ""
			for marker, label := range map[string]string{"1 0 0 rg": "red", "0 1 0 rg": "green", "0 0 1 rg": "blue"} {
				if strings.Contains(stream, marker) {
					found = label
				}
			}
			pos := strings.Index(content, name+" Do")
			if found != "" {
				color = found
				colorPos = pos
			} else if pos >= 0 {
				otherPos = pos
			}
		}
		order := 0
		if colorPos >= 0 && otherPos >= 0 {
			if colorPos > otherPos {
				order = 1
			} else {
				order = -1
			}
		}
		colors = append(colors, color)
		positions = append(positions, order)
	}
	return colors, positions
}
