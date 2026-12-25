package client

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func report(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../sources/pdftk-experiments.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, found := strings.Cut(string(data), "\n$ pdftk "+name+"\n")
	text, _, ended := strings.Cut(rest, "exit 0\n")
	if !found || !ended {
		t.Fatalf("no run of %s", name)
	}
	return text
}

func TestParseReport(t *testing.T) {
	r, err := parseReport(report(t, "form.pdf dump_data"))
	if err != nil || len(r.Pages) != 1 || r.Pages[0].Height != 300 || !slices.Equal(r.Bookmarks, []Bookmark{{"Chapter 1", 1, 1}}) || r.Info[0] != (Entry{"Author", "Me"}) || len(r.IDs) != 2 {
		t.Errorf("%+v %v", r, err)
	}
	if r, err := parseReport(report(t, "z3.pdf dump_data")); err != nil || r.lostBookmarks() != 1 || len(r.Pages) != 3 {
		t.Errorf("%+v %v", r, err)
	}
	const page = "PageMediaBegin\nPageMediaNumber: 1\nPageMediaRotation: 90\nPageMediaRect: 0 0 2,000 10\nPageMediaDimensions: 2,000 10\n"
	// A value holds lines that look like the report.
	forged := "InfoBegin\nInfoKey: Title\nInfoValue: a\nNumberOfPages: 9\nInfoBegin\nNumberOfPages: 1\nBookmarkBegin\nBookmarkTitle: b\nBookmarkLevel: 7\n\nBookmarkLevel: 1\nBookmarkPageNumber: 1\n"
	r, err = parseReport(forged + page)
	if err != nil || r.Info[0].Value != "a\nNumberOfPages: 9\nInfoBegin" || !slices.Equal(r.Bookmarks, []Bookmark{{"b\nBookmarkLevel: 7\n", 1, 1}}) || r.Pages[0].Width != 2000 {
		t.Errorf("%+v %v", r, err)
	}
	for _, text := range []string{
		"", "NumberOfPages: 1\n", "NumberOfPages: 2\n" + page, page, "NumberOfPages: 1\n" + strings.Replace(page, "Number: 1", "Number: 2", 1),
		"NumberOfPages: 1\n" + strings.Replace(page, "2,000 10\n", "wide\n", 2), "NumberOfPages: 1\nBookmarkBegin\nBookmarkTitle: x\n" + page,
		"NumberOfPages: 1\n" + page + "PageLabelBegin\nPageLabelNewIndex: x\nPageLabelStart: 1\nPageLabelNumStyle: NoNumber\n",
		"NumberOfPages: 1\n" + page + "PageLabelBegin\nPageLabelNewIndex: 1\nPageLabelStart: x\nPageLabelNumStyle: NoNumber\n",
	} {
		var bad *BrokenError
		if _, err := parseReport(text); !errors.As(err, &bad) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestParseFields(t *testing.T) {
	list, err := parseFields(report(t, "form.pdf dump_data_fields"))
	if err != nil || len(list) != 3 || list[0].Label != "Your name" || list[0].MaxLength != 20 || !slices.Equal(list[1].Options, []string{"red", "blue"}) {
		t.Errorf("%+v %v", list, err)
	}
	list, err = parseFields("---\nFieldType: Text\nFieldName: n\nFieldFlags: 0\nFieldValue: one\nFieldName: fake\n---\nend\nFieldJustification: Left\n")
	if err != nil || len(list) != 1 || list[0].Name != "n" || list[0].Value != "one\nFieldName: fake\n---\nend" {
		t.Errorf("%+v %v", list, err)
	}
	for _, text := range []string{"words\n", "---\nFieldName: n\n", "---\nFieldType: Text\nFieldName: n\n", "---\nFieldType: Text\nFieldName: n\nFieldFlags: 0\nFieldMaxLength: x\n"} {
		if list, err := parseFields(text); err == nil {
			t.Errorf("%q: %+v", text, list)
		}
	}
}

func TestParseAnnotations(t *testing.T) {
	list, err := parseAnnotations(report(t, "form.pdf dump_data_annots"))
	if err != nil || len(list) != 4 || list[3].URI != "https://example.com/" || !slices.Equal(list[3].Rect, []float64{10, 10, 60, 30}) {
		t.Errorf("%+v %v", list, err)
	}
	const item = "NumberOfPages: 1\n---\nAnnotSubtype: Link\nAnnotRect: 1 2 3 4\nAnnotPageNumber: 1\n"
	for _, text := range []string{"", strings.Replace(item, "3 4", "3", 1), strings.Replace(item, "1 2", "x 2", 1), strings.Replace(item, "PageNumber: 1", "PageNumber: x", 1)} {
		if list, err := parseAnnotations(text); err == nil {
			t.Errorf("%q: %+v", text, list)
		}
	}
}

// TestPlan holds page lists that pdftk 3.3.3 gave for the same ranges.
func TestPlan(t *testing.T) {
	docs := []Report{{Pages: make([]Page, 6)}, {Pages: []Page{{}, {Rotation: 90}}}}
	for _, tc := range []struct {
		ranges, want string
		shuffled     bool
	}{
		{"", "A1:0 A2:0 A3:0 A4:0 A5:0 A6:0 B1:0 B2:90", false},
		{"6-1even", "A6:0 A4:0 A2:0", false},
		{"1-6~5-6 r1", "A1:0 A2:0 A3:0 A4:0 A6:0", false},
		{"rend r3-r2", "A1:0 A4:0 A5:0", false},
		{"~2~3-end Bleft", "A1:0 B1:270 B2:0", false},
		{"B2right B2down B2north B2west", "B2:180 B2:270 B2:0 B2:270", false},
		{"A1-3 Bend-1", "A1:0 B2:90 A2:0 B1:0 A3:0", true},
	} {
		list, err := plan(strings.Fields(tc.ranges), docs, tc.shuffled)
		var got []string
		for _, s := range list {
			got = append(got, fmt.Sprintf("%s%d:%d", handle(s.input), s.page, s.rotation))
		}
		if err != nil || strings.Join(got, " ") != tc.want {
			t.Errorf("%s: %s %v", tc.ranges, got, err)
		}
	}
	for text, hint := range map[string]string{"left": "range", "~5-1": "range", "1..2": "range", "C": "handle", "7": "page", "1-3~9": "page", "99999999999999999999": "page", "2odd": "empty"} {
		var bad *UsageError
		if _, err := plan([]string{text}, docs, false); !errors.As(err, &bad) || bad.Hint != hint {
			t.Errorf("%s: %v", text, err)
		}
	}
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA"} {
		if got := handle(i); got != want {
			t.Errorf("handle %d = %s", i, got)
		}
	}
}

func TestReadFacts(t *testing.T) {
	path := t.TempDir() + "/x"
	text := "%PDF-1.4\n1 0 obj << /Type /Catalog /Metadata 2 0 R >> endobj\n3 0 obj << /Metadata 4 0 R /Filter /FlateDecode >>\nstream\n/XFA /EF /NeedAppearances true\nendstream endobj\n5 0 obj << /Filter /Standard /R 3 /P -44 >> endobj\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	want := Facts{Compressed: 1, XMP: true, Revision: 3, Permissions: -44}
	if got, err := readFacts(path); err != nil || got != want {
		t.Errorf("%+v %v", got, err)
	}
}
