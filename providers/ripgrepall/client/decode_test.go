package client

import (
	"strings"
	"testing"
)

func TestSearches(t *testing.T) {
	const line = `{"type":"match","data":{"path":{"text":"a"},"lines":{"text":"alpha"},"line_number":1}}` + "\n"
	const end = `{"type":"summary","data":{"stats":{"matched_lines":1,"matches":1,"searches":1,"bytes_searched":5}}}` + "\n"
	for name, tc := range map[string]struct {
		decode decoder
		text   string
		exit   int
		count  int
		good   bool
	}{
		"count":              {counts, "a\x002\n", 0, 2, true},
		"count cut":          {counts, "a\x002", 0, 0, false},
		"count without path": {counts, "2\n", 0, 0, false},
		"count after skip":   {counts, "", 2, 0, true},
		"count none":         {counts, "", 1, 0, true},
		"count lost":         {counts, "", 0, 0, false},
		"paths":              {paths, "a\nb\x00", 0, 1, true},
		"paths cut":          {paths, "a", 0, 0, false},
		"rest none":          {rest, "", 0, 0, true},
		"rest none, exit 1":  {rest, "", 1, 0, true},
		"rest cut":           {rest, "a", 0, 0, false},
		"quiet":              {quiet, "", 0, 1, true},
		"quiet text":         {quiet, "a", 0, 0, false},
		"events":             {events(true), line + end, 0, 1, true},
		"events cut":         {events(true), line, 0, 0, false},
		"events after end":   {events(true), line + end + line, 0, 0, false},
		"events lost":        {events(true), end, 0, 0, false},
		"events unknown":     {events(true), `{"type":"odd"}` + "\n" + line + end, 0, 0, false},
	} {
		if f, ok := tc.decode(tc.text, tc.exit); ok != tc.good || ok && f.Count != tc.count {
			t.Errorf("%s: %+v %v", name, f, ok)
		}
	}
}

func TestLists(t *testing.T) {
	if list, ok := adapters("Adapters:\n - **zip**\n     Reads\n - **tar**\n"); !ok || len(list) != 2 {
		t.Errorf("%v", list)
	}
	if list, ok := types("pdf: *.pdf\n"); !ok || len(list) != 1 {
		t.Errorf("%v", list)
	}
	if s, ok := schema(`{"title":"rga configuration","properties":{"cache":{}}}`); !ok || len(s) != 2 {
		t.Errorf("%v", s)
	}
	for _, text := range []string{"", "Adapters:\n", "Adapters:\n - **zip\n", "Adapters:\n - **zip**\n - **ta\n"} {
		if list, ok := adapters(text); ok {
			t.Errorf("adapters accepted %q: %v", text, list)
		}
	}
	for _, text := range []string{"", "pdf\n", "pdf: *.pdf"} {
		if list, ok := types(text); ok {
			t.Errorf("types accepted %q: %v", text, list)
		}
	}
	for _, text := range []string{"", `{"properties":{"a":{}}}`, `{"title":"rga configuration","properties":{}}`} {
		if s, ok := schema(text); ok {
			t.Errorf("schema accepted %q: %v", text, s)
		}
	}
}

func TestVideoDamage(t *testing.T) {
	for stderr, want := range map[string]string{"": "", "[in#0] File ended prematurely\n": "File ended prematurely", "first\n[in#0] Invalid data\n": "FFmpeg cannot read it: [in#0] Invalid data"} {
		exit := 0
		if strings.Contains(stderr, "Invalid") {
			exit = 183
		}
		if got := videoDamage(exit, stderr); got != want {
			t.Errorf("%q: %q", stderr, got)
		}
	}
}
