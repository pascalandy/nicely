package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInactiveRuleCannotPublish(t *testing.T) {
	const cfg = "rules: [{locations: [.], tags: [red], actions: [{copy: dest.bin}]}, {locations: [.], tags: [blue], actions: [{copy: other.bin}]}]"
	_, manifest, call, inbox := setupCopyHarness(t, cfg)
	t.Setenv("ORGANIZE_COPY_HELPER", "blue")
	call.Flags["tags"] = "red"
	got, problem := Execute(t.Context(), call, manifest, Request{Verb: "run", Config: "copy.yaml", Directory: "inbox", Tags: "red"})
	if problem == nil || got.Count != 0 || strings.Contains(strings.Join(got.Lines, " "), "Copy to ") {
		t.Errorf("reported inactive rule: %+v", got)
	}
	for _, name := range []string{"dest.bin", "other.bin"} {
		if _, err := os.Stat(filepath.Join(inbox, name)); !os.IsNotExist(err) {
			t.Errorf("unexpected %s: %v", name, err)
		}
	}
	checkNoStage(t, inbox)
}

func TestConflictMustNameRequestedFile(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"b.csv","msg":"\"%s\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"move","path":"b.csv","msg":"Move to /work/r 2.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{{Actions: []map[string]string{{"move": "r.bin"}}}}
	for _, target := range []string{"/work/r.bin", "/work/other.bin", "/work/sub/r.bin"} {
		got, ok := report(fmt.Sprintf(events, target), false, "", rules, reportContext{base: "/work", invalid: "invalid"})
		if ok != (target == "/work/r.bin") || (!ok && got.Count != 0) {
			t.Errorf("%s: %+v ok=%v", target, got, ok)
		}
	}
}

func TestInterruptedChainCannotResumeAsAnotherRule(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to temp.bin"}
{"type":"MSG","rule_nr":1,"sender":"rename","path":"temp.bin","msg":"Renaming to next.bin"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"next.bin","msg":"Move to /work/final.bin"}
{"type":"MSG","rule_nr":2,"sender":"conflict","path":"b.csv","msg":"\"/work/r.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":2,"sender":"move","path":"b.csv","msg":"Move to /work/r 2.bin"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "temp.bin"}, {"rename": "next.bin"}, {"move": "final.bin"}}},
		{Actions: []map[string]string{{"move": "final.bin"}}},
		{Actions: []map[string]string{{"move": "r.bin"}}},
	}
	numbered := strings.Replace(events, `{"type":"MSG","rule_nr":1,"sender":"rename"`, `{"type":"MSG","rule_nr":1,"sender":"conflict","path":"temp.bin","msg":"\"next.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":1,"sender":"rename"`, 1)
	numbered = strings.Replace(numbered, `"path":"next.bin"`, `"path":"next 2.bin"`, 1)
	for _, text := range []string{events, numbered} {
		got, ok := report(text, false, "", rules, reportContext{base: "/work", invalid: "invalid"})
		if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[1].Path != "b.csv" || got.Items[1].Message != "Move to /work/r 2.bin" {
			t.Fatal(got)
		}
	}
}

func TestActiveRulesKeepOriginalIndices(t *testing.T) {
	var rules []rule
	for _, tags := range [][]string{{"blue"}, nil, {"red"}, {"red", "blue"}, {"always"}, {"never"}, {"red", "never"}, {"never", "always"}, {"Red"}} {
		rules = append(rules, rule{Tags: tags, Actions: []map[string]string{{"rename": "out.txt"}}})
	}
	for filter, want := range map[string]string{"": "0123478", "red": "2347", "blue": "0347", "red,blue": "02347", "never": "4567", "Red": "478", "unknown": "47"} {
		got := ""
		for i, r := range activeRules(rules, filter) {
			if len(r.Actions) != 0 {
				got += fmt.Sprint(i)
			}
		}
		if got != want {
			t.Errorf("%q: got %s, want %s", filter, got, want)
		}
	}
}

func TestCopyAnnouncementAndFailure(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"info","sender":"rename","path":"a.txt","msg":"Renaming to renamed.txt"}
{"type":"MSG","rule_nr":1,"level":"info","sender":"copy","path":"b.csv","msg":"Copy to /work/.ncly-organize-test/new.csv"}
{"type":"MSG","rule_nr":%d,"level":"error","sender":"copy","path":"b.csv","msg":"Permission denied: /work/.ncly-organize-test/new.csv"}
{"type":"REPORT","success_count":%d,"error_count":1}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "renamed.txt"}}},
		{Actions: []map[string]string{{"copy": "new.csv"}}},
		{Actions: []map[string]string{{"copy": "second.csv"}}},
	}
	for _, i := range []int{1, 2} {
		got, ok := report(fmt.Sprintf(events, i, i), false, "/work/.ncly-organize-test", rules, reportContext{base: "/work", invalid: "invalid"})
		if !ok || got.Count != i || got.ErrorCount != 1 || len(got.Items) != i+1 || len(got.copies) != i-1 || len(got.Lines) != i+1 || got.Items[0].Message != "Renaming to renamed.txt" || got.Items[i].Err != "Permission denied: /work/new.csv" {
			t.Errorf("rule %d: %+v ok=%v", i, got, ok)
		}
	}
}
