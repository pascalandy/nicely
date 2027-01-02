package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRawSourceAndDeclaredDestination(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to temp.bin"}
{"type":"MSG","rule_nr":0,"sender":"copy","path":"%s","msg":"Copy to %s"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{{Actions: []map[string]string{{"rename": "temp.bin"}, {"copy": "result.bin"}}}}
	for _, tc := range []struct {
		name, src, dst string
		ok             bool
	}{
		{"control", "temp.bin", "result.bin", true},
		{"stage-source", ".ncly-organize-test/temp.bin", "result.bin", false},
		{"other-destination", "temp.bin", "other.bin", false},
		{"unrequested-number", "temp.bin", "result 2.bin", false},
		{"other-directory", "temp.bin", "sub/result.bin", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stage := filepath.Join(t.TempDir(), ".ncly-organize-test")
			target := filepath.Join(stage, tc.dst)
			if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("alpha"), 0o600); err != nil {
				t.Fatal(err)
			}
			got, ok := report(fmt.Sprintf(events, tc.src, target), false, stage, rules, reportContext{base: "/work", invalid: "unknown"})
			if ok != tc.ok || (!ok && (got.Count != 0 || len(got.copies) != 0 || strings.Contains(strings.Join(got.Lines, " "), filepath.Base(stage)))) {
				t.Fatal(ok, got)
			}
		})
	}
}

func TestTerminalActionMustMatch(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"%s","path":"a.txt","msg":"%s"}
{"type":"REPORT","success_count":1,"error_count":0}`
	for _, tc := range []struct{ action, message string }{
		{"rename", "Renaming to other.bin"},
		{"move", "Move to /work/other.bin"},
		{"copy", "Copy to /work/other.bin"},
	} {
		rules := []rule{{Actions: []map[string]string{{tc.action: "result.bin"}}}}
		got, ok := report(fmt.Sprintf(events, tc.action, tc.message), false, "", rules, reportContext{base: "/work", invalid: "unknown"})
		if ok || got.Count != 0 || strings.Contains(strings.Join(got.Lines, " "), "other.bin") {
			t.Errorf("%s: %+v", tc.action, got)
		}
	}
}

func TestRecoverIndependentMoveWithConflict(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to temp.txt"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"temp.txt","msg":"Move to /work/unverified.bin"}
{"type":"MSG","rule_nr":2,"sender":"conflict","path":"b.csv","msg":"\"/work/r.csv\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":2,"sender":"move","path":"b.csv","msg":"Move to /work/r 2.csv"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "temp.txt"}, {"move": "unverified.bin"}}},
		{Actions: []map[string]string{{"move": "unverified.bin"}}},
		{Actions: []map[string]string{{"move": "r.csv"}}},
	}
	got, ok := report(events, false, "", rules, reportContext{base: "/work", invalid: "unknown"})
	if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[1].Path != "b.csv" || got.Items[1].Message != "Move to /work/r 2.csv" || !strings.Contains(strings.Join(got.Lines, " "), "already exists") {
		t.Fatal(got)
	}
}

func TestNumberedCopyNeedsAnEarlierDestination(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"copy","path":"sub/a.txt","msg":"Copy to %s/archive/out.bin"}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/b.txt","msg":"\"%s/archive/out.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"copy","path":"sub/b.txt","msg":"Copy to %s/%s"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{{Locations: []string{"sub"}, Actions: []map[string]string{{"copy": "archive/out.bin"}}}}
	stage := t.TempDir()
	for _, name := range []string{"archive/out 2.bin", "archive/out 5.bin", "archive/other 2.bin", "out 2.bin"} {
		got, ok := report(fmt.Sprintf(events, stage, stage, stage, name), false, stage, rules, reportContext{invalid: "unknown"})
		want := name == "archive/out 2.bin"
		if ok != want || (want && (got.Count != 2 || len(got.copies) != 2 || got.copies[1].rel != name)) {
			t.Errorf("%s: %+v ok=%v", name, got, ok)
		}
	}
}
