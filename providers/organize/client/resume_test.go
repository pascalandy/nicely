package client

import (
	"fmt"
	"strings"
	"testing"
)

func TestSimulatedCopyToSelf(t *testing.T) {
	const notice = `{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/a.txt","msg":"\"/work/sub/a.txt\" already exists! (Conflict mode is \"rename_new\")"}`
	const skip = `{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/a.txt","msg":"Same resource: Skipped."}`
	for _, tc := range []struct {
		name, dst, first, second string
		sim, want                bool
	}{
		{"file", "sub/a.txt", notice, skip, true, true},
		{"folder", "sub", notice, skip, true, true},
		{"execution", "sub/a.txt", notice, skip, false, false},
		{"missing-notice", "sub/a.txt", "", skip, true, false},
		{"other-source", "sub/a.txt", notice, strings.Replace(skip, "a.txt", "b.txt", 1), true, false},
		{"other-target", "sub/b.txt", strings.Replace(notice, "/work/sub/a.txt", "/work/sub/b.txt", 1), skip, true, false},
		{"wrong-notice", "sub/a.txt", strings.Replace(notice, "/work/sub/a.txt", "/work/sub/b.txt", 1), skip, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"type":"START","simulate":%t}`, tc.sim) + "\n"
			if tc.first != "" {
				body += tc.first + "\n"
			}
			body += tc.second + "\n" + `{"type":"REPORT","success_count":1,"error_count":0}`
			rules := []rule{{Locations: []string{"sub"}, Actions: []map[string]string{{"copy": tc.dst}}}}
			got, ok := report(body, tc.sim, "", rules, reportContext{base: "/work", invalid: "invalid"})
			if ok != tc.want || got.Count != len(got.Items)-got.ErrorCount || len(got.copies) != 0 || (ok && (got.Count != 1 || len(got.Lines) != 2 || got.Items[0].Message != "Same resource: Skipped.")) {
				t.Fatal(got, ok)
			}
		})
	}
}

func TestIndependentChainWithinRule(t *testing.T) {
	const start = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"one/a.txt","msg":"Renaming to step.bin"}
`
	const bad = `{"type":"MSG","rule_nr":0,"sender":"move","path":"one/step.bin","msg":"Move to /work/other/step.bin"}
`
	const fragment = `{"type":"MSG","rule_nr":0,"sender":"move","path":"one/step.bin","msg":"Move to /work/archive/step.bin"}
`
	const next = `{"type":"MSG","rule_nr":0,"sender":"rename","path":"two/b.txt","msg":"Renaming to step.bin"}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"two/step.bin","msg":"\"/work/archive/step.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"move","path":"two/step.bin","msg":"Move to /work/archive/step 2.bin"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{{Locations: []string{"one", "two"}, Filters: []map[string]string{{"extension": "txt"}}, Actions: []map[string]string{{"rename": "step.bin"}, {"move": "archive"}}}}
	for name, middle := range map[string]string{"invalid": bad, "fragment": bad + fragment, "missing": "", "reused": bad} {
		t.Run(name, func(t *testing.T) {
			tail, source := next, "two/b.txt"
			if name == "reused" {
				tail = strings.ReplaceAll(next, "two/", "one/")
				source = "one/b.txt"
			}
			got, ok := report(start+middle+tail, false, "", rules, reportContext{base: "/work", invalid: "invalid"})
			if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[0].Path != "one/a.txt" || got.Items[0].Err != "invalid" || got.Items[1].Path != source || got.Items[1].Message != "Move to /work/archive/step 2.bin" {
				t.Fatal(got, ok)
			}
		})
	}
}

func TestIndependentChainAfterIncompleteConflict(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"conflict","path":"one/a.txt","msg":"\"one/step.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"two/b.txt","msg":"Renaming to step.bin"}
{"type":"MSG","rule_nr":0,"sender":"move","path":"two/step.bin","msg":"Move to /work/archive/step.bin"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{{Locations: []string{"one", "two"}, Filters: []map[string]string{{"extension": "txt"}}, Actions: []map[string]string{{"rename": "step.bin"}, {"move": "archive"}}}}
	got, ok := report(events, false, "", rules, reportContext{base: "/work", invalid: "invalid"})
	if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[0].Path != "one/a.txt" || got.Items[1].Path != "two/b.txt" || got.Items[1].Message != "Move to /work/archive/step.bin" {
		t.Fatal(got, ok)
	}
}
