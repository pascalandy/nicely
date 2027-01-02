package client

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestActionPathContinuity(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"%s","path":"sub/a.txt","msg":"%s"}
{"type":"MSG","rule_nr":0,"sender":"copy","path":"%s","msg":"Copy to %s"}
{"type":"REPORT","success_count":1,"error_count":0}`
	stage := t.TempDir()
	for _, tc := range []struct {
		action, message, next string
		valid                 bool
	}{
		{"rename", "Renaming to temp.txt", "sub/temp.txt", true},
		{"rename", "Renaming to temp.txt", "b.csv", false},
		{"rename", "Renaming to temp.txt", "other/temp.txt", false},
		{"move", "Move to /work/temp.txt", "/work/temp.txt", true},
		{"move", "Move to /work/temp.txt", "/work/b.csv", false},
	} {
		rules := []rule{{Actions: []map[string]string{{tc.action: "temp.txt"}, {"copy": "out.bin"}}}}
		text := fmt.Sprintf(events, tc.action, tc.message, tc.next, filepath.Join(stage, "out.bin"))
		got, ok := report(text, false, stage, rules, reportContext{base: "/work", invalid: "unknown"})
		if ok != tc.valid || (!ok && (got.Count != 0 || len(got.copies) != 0 || strings.Contains(strings.Join(got.Lines, " "), stage))) {
			t.Errorf("%s %s: %+v, ok=%v", tc.action, tc.next, got, ok)
		}
	}
}

func TestRecoveredRenameRetainsConflict(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to temp.txt"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"temp.txt","msg":"Move to unverified.bin"}
{"type":"MSG","rule_nr":2,"sender":"conflict","path":"b.csv","msg":"\"r.csv\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":2,"sender":"rename","path":"b.csv","msg":"Renaming to r.csv"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "temp.txt"}, {"move": "unverified.bin"}}},
		{Actions: []map[string]string{{"move": "unverified.bin"}}},
		{Actions: []map[string]string{{"rename": "r.csv"}}},
	}
	got, ok := report(events, false, "", rules, reportContext{base: "/work", invalid: "unknown", conflict: "inspect"})
	if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[1].Message != "inspect" || !strings.Contains(strings.Join(got.Lines, " "), "already exists") {
		t.Fatal(got)
	}
}

func TestRenameConflictChecksObservedPath(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/a.txt","msg":"\"sub/temp.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"sub/a.txt","msg":"Renaming to temp.bin"}
{"type":"MSG","rule_nr":0,"sender":"move","path":"%s","msg":"Move to /work/final.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{{Actions: []map[string]string{{"rename": "temp.bin"}, {"move": "final.bin"}}}}
	for _, tc := range []struct {
		path  string
		valid bool
	}{
		{"sub/temp 17.bin", true}, {"sub/temp.bin", false}, {"sub/other 2.bin", false}, {"other/temp 2.bin", false}, {"sub/temp 1.bin", false},
	} {
		got, ok := report(fmt.Sprintf(events, tc.path), false, "", rules, reportContext{base: "/work", conflict: "inspect", invalid: "invalid"})
		if ok != tc.valid || (ok && got.Lines[1] != "sub/a.txt: inspect") {
			t.Errorf("%s: %+v ok=%v", tc.path, got, ok)
		}
	}
}

func TestSkippedRenameKeepsSourcePath(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"a.txt","msg":"\"a.txt\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"a.txt","msg":"Same resource: Skipped."}
{"type":"MSG","rule_nr":0,"sender":"move","path":"a.txt","msg":"Move to /work/final.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{{Actions: []map[string]string{{"rename": "a.txt"}, {"move": "final.bin"}}}}
	got, ok := report(events, false, "", rules, reportContext{base: "/work", invalid: "invalid"})
	if !ok || got.Count != 1 || got.Items[0].Path != "a.txt" {
		t.Fatal(got)
	}
}
