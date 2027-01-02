package client

import (
	"fmt"
	"strings"
	"testing"
)

func TestFailedActionIsNotAlsoASuccess(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"info","sender":"%s","path":"sub/a.txt","msg":"%s"}
{"type":"MSG","rule_nr":%d,"level":"error","sender":"%s","path":"sub/a.txt","msg":"Permission denied"}
{"type":"REPORT","success_count":%d,"error_count":1}`
	for action, message := range map[string]string{"rename": "Renaming to done.bin", "move": "Move to /work/done.bin", "copy": "Copy to /work/.stage/done.bin"} {
		rules := []rule{{Actions: []map[string]string{{action: "done.bin"}}}, {Actions: []map[string]string{{action: "other.bin"}}}}
		for _, index := range []int{0, 1} {
			got, ok := report(fmt.Sprintf(events, action, message, index, action, index), false, "/work/.stage", rules, reportContext{base: "/work", invalid: "unknown"})
			if !ok || got.Count != index || got.ErrorCount != 1 || len(got.Items) != index+1 || len(got.Lines) != index+1 || got.Items[index].Err != "Permission denied" {
				t.Errorf("action %s error rule %d: %+v ok=%v", action, index, got, ok)
			}
		}
	}
}

func TestMoveToSelfThenCopy(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/a.txt","msg":"\"/work/sub/a.txt\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/a.txt","msg":"Same resource: Skipped."}
{"type":"MSG","rule_nr":0,"sender":"copy","path":"sub/a.txt","msg":"Copy to /work/.stage/last.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	for _, target := range []string{"sub/a.txt", "sub", "sub/other.txt"} {
		rules := []rule{{Locations: []string{"sub"}, Actions: []map[string]string{{"move": target}, {"copy": "last.bin"}}}}
		got, ok := report(events, false, "/work/.stage", rules, reportContext{base: "/work", invalid: "unknown"})
		if ok != (target != "sub/other.txt") || (ok && (got.Count != 1 || len(got.copies) != 1 || got.Items[0].Path != "sub/a.txt")) {
			t.Errorf("target %s: %+v ok=%v", target, got, ok)
		}
	}
}

func TestOnlyObservedNumberedFragmentIsExcluded(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"sub/a.txt","msg":"Renaming to temp.bin"}
{"type":"MSG","rule_nr":1,"sender":"conflict","path":"sub/temp.bin","msg":"\"sub/next.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":1,"sender":"rename","path":"sub/temp.bin","msg":"Renaming to next.bin"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"sub/next 3.bin","msg":"Move to /work/final.bin"}
{"type":"MSG","rule_nr":2,"sender":"move","path":"sub/next 2.bin","msg":"Move to /work/archive/next 2.bin"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "temp.bin"}, {"rename": "next.bin"}, {"move": "final.bin"}}},
		{Actions: []map[string]string{{"move": "final.bin"}}},
		{Actions: []map[string]string{{"move": "archive"}}},
	}
	got, ok := report(events, false, "", rules, reportContext{base: "/work", invalid: "unknown"})
	if ok || got.Count != 1 || len(got.Items) != 2 || got.Items[1].Path != "sub/next 2.bin" || strings.Contains(strings.Join(got.Lines, " "), "next 3.bin") {
		t.Fatal(got)
	}
}

func TestInitialExtensionFilter(t *testing.T) {
	for _, tc := range []struct {
		path, filter string
		want         bool
	}{
		{"a.txt", "pdf", false}, {"a.TXT", ".txt PDF", true}, {"a.tar.gz", "tar.gz", false}, {"a.tar.gz", "GZ", true}, {".txt", "txt", false}, {"..txt", "txt", false}, {".a.txt", "txt", true}, {"a..txt", "txt", true}, {"plain", " ", false}, {"x.bin", " ", true}, {"trailing.", " ", false},
	} {
		r := rule{Filters: []map[string]string{{"extension": tc.filter}}}
		if got := sourceInRule(tc.path, r); got != tc.want {
			t.Errorf("%q %q: %v", tc.path, tc.filter, got)
		}
	}
}
