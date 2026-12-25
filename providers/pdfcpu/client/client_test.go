package client

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSelectPages(t *testing.T) {
	for text, want := range map[string][]int{
		"": {1, 2, 3, 4, 5}, "2": {2}, "2-3": {2, 3}, "4-": {4, 5}, "-2": {1, 2}, "even": {2, 4}, "odd,2": {1, 3, 5, 2}, "3,1,1": {3, 1, 1},
	} {
		s, err := selectPages(text, 5)
		if err != nil || !slices.Equal(s.Pages, want) {
			t.Errorf("%q: %v %v", text, s.Pages, err)
		}
	}
	for text, want := range map[string]string{"6": string(CodePageNotFound), "5-6": string(CodePageNotFound), "0": "USAGE_INVALID", "2-1": "USAGE_INVALID", "-": "USAGE_INVALID", "1,": "USAGE_INVALID", "l": "USAGE_INVALID", "!2": "USAGE_INVALID", "+1": "USAGE_INVALID"} {
		if _, err := selectPages(text, 5); err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%q: %v", text, err)
		}
	}
	if _, err := selectPages("even", 1); err == nil {
		t.Error("even of one page passed")
	}
}

func TestResolve(t *testing.T) {
	names := map[string]string{"files/logo": "$pics/logo.png", "dirs/pics": "/data"}
	for path, want := range map[string]string{"a.png": "a.png", "$logo": "/data/logo.png", "$pics/b.png": "/data/b.png"} {
		if got := resolve(path, names); got != want {
			t.Errorf("%s: %s", path, got)
		}
	}
}

func TestCSVRecords(t *testing.T) {
	for text, want := range map[string]int{"a,*b\n1,2\n3,4\n": 2, "a,b\n": -1, "": -1, "a,b\n1\n": -1, "@img(page:1),a\nx,1\n": -1, ",a\n1,2\n": -1} {
		path := filepath.Join(t.TempDir(), "x.csv")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		records, err := csvRecords(path)
		if want < 0 && err == nil || want >= 0 && (err != nil || len(records) != want || records[1][1].Name != "b" || records[1][1].Value != "4") {
			t.Errorf("%q: %v %v", text, records, err)
		}
	}
}

func TestTaken(t *testing.T) {
	fields := []Field{{Kind: "textfield", ID: "1", Name: "a", Value: "x"}, {Kind: "checkbox", ID: "2", Name: "b", Value: true}}
	for value, want := range map[string]bool{"x": true, "y": false, "*y": true} {
		if got := taken(fields, []Field{{Name: "a", Value: value}, {Name: "b", Value: "t"}}); got != want {
			t.Errorf("%s: %v", value, got)
		}
	}
}
