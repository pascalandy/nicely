package client

import (
	"fmt"
	"strings"
	"testing"
)

func TestStagedFolderOccupiesCopyName(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"copy","path":"one/meta.txt","msg":"Copy to /work/.stage/archive/report/meta.txt"}
%s{"type":"MSG","rule_nr":1,"sender":"copy","path":"two/report","msg":"Copy to /work/.stage/archive/%s"}
{"type":"REPORT","success_count":2,"error_count":0}`
	const conflict = `{"type":"MSG","rule_nr":1,"sender":"conflict","path":"two/report","msg":"\"/work/.stage/archive/report\" already exists! (Conflict mode is \"rename_new\")"}
`
	rules := []rule{{Locations: []string{"one"}, Actions: []map[string]string{{"copy": "archive/report"}}}, {Locations: []string{"two"}, Actions: []map[string]string{{"copy": "archive"}}}}
	for _, tc := range []struct {
		notice, name string
		valid        bool
	}{
		{conflict, "report 2", true}, {conflict, "report", false}, {conflict, "report 3", false}, {"", "report 2", false}, {"", "report", false},
	} {
		got, ok := report(fmt.Sprintf(events, tc.notice, tc.name), false, "/work/.stage", rules, reportContext{base: "/work", invalid: "invalid"})
		if ok != tc.valid || (ok && (got.Count != 2 || len(got.copies) != 2 || got.copies[1].rel != "archive/report 2")) {
			t.Errorf("%q conflict=%v: %+v ok=%v", tc.name, tc.notice != "", got, ok)
		}
	}
}

func TestSelfCopyRequiresSkipInPreview(t *testing.T) {
	const start = `{"type":"START","simulate":true}
`
	const notice = `{"type":"MSG","rule_nr":0,"sender":"conflict","path":"sub/a.txt","msg":"\"/work/sub/a.txt\" already exists! (Conflict mode is \"rename_new\")"}
`
	const direct = `{"type":"MSG","rule_nr":0,"sender":"copy","path":"sub/a.txt","msg":"Copy to /work/sub/a.txt"}
{"type":"REPORT","success_count":1,"error_count":0}`
	for _, dst := range []string{"sub", "sub/a.txt"} {
		rules := []rule{{Locations: []string{"sub"}, Actions: []map[string]string{{"copy": dst}}}}
		for _, body := range []string{direct, notice + strings.Replace(direct, "/work/sub/a.txt", "/work/sub/a 2.txt", 1)} {
			got, ok := report(start+body, true, "", rules, reportContext{base: "/work", invalid: "invalid"})
			if ok || got.Count != 0 {
				t.Errorf("%s: %+v ok=%v", dst, got, ok)
			}
		}
	}
	const renamed = `{"type":"MSG","rule_nr":0,"sender":"rename","path":"sub/a.txt","msg":"Renaming to temp.bin"}
`
	rules := []rule{{Locations: []string{"sub"}, Actions: []map[string]string{{"rename": "temp.bin"}, {"copy": "sub/temp.bin"}}}}
	got, ok := report(start+renamed+strings.ReplaceAll(direct, "a.txt", "temp.bin"), true, "", rules, reportContext{base: "/work", invalid: "invalid"})
	if !ok || got.Count != 1 {
		t.Fatal(got, ok)
	}
}

func TestEmptyMessageDoesNotHideLaterChains(t *testing.T) {
	const start = `{"type":"START","simulate":false}
`
	const pair = `{"type":"MSG","rule_nr":0,"sender":"rename","path":"%s.txt","msg":"%s"}
{"type":"MSG","rule_nr":0,"sender":"move","path":"step.bin","msg":"Move to /work/archive/step.bin"}
`
	rules := []rule{{Locations: []string{"."}, Filters: []map[string]string{{"extension": "txt"}}, Actions: []map[string]string{{"rename": "step.bin"}, {"move": "archive"}}}}
	for _, order := range []string{"abc", "cba"} {
		for missing := range 3 {
			text := start
			for i, letter := range order {
				msg := "Renaming to step.bin"
				if i == missing {
					msg = ""
				}
				text += fmt.Sprintf(pair, string(letter), msg)
			}
			got, ok := report(text+`{"type":"REPORT","success_count":3,"error_count":0}`, false, "", rules, reportContext{base: "/work", invalid: "invalid"})
			if ok || got.Count != 2 || got.ErrorCount != 1 || len(got.Items) != 3 {
				t.Errorf("%s/%d: %+v", order, missing, got)
				continue
			}
			for i, it := range got.Items {
				if it.Path != string(order[i])+".txt" || (it.Err != "") != (i == missing) {
					t.Errorf("%s/%d: %+v", order, missing, it)
				}
			}
		}
	}
}
