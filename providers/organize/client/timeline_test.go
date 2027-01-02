package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileCreatedForLaterRule(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "two"), 0o700); err != nil {
		t.Fatal(err)
	}
	rules := []rule{
		{Locations: []string{"."}, Actions: []map[string]string{{"move": "two/b.txt"}}},
		{Locations: []string{"two/b.txt"}, Actions: []map[string]string{{"rename": "out.bin"}}},
	}
	if err := validateRulePaths(config{Rules: rules}, base, rules); err != nil {
		t.Fatal(err)
	}
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"path":"a.txt","sender":"move","msg":"Move to %s/two/b.txt"}
{"type":"MSG","rule_nr":1,"path":"two/b.txt","sender":"rename","msg":"Renaming to out.bin"}
{"type":"REPORT","success_count":2,"error_count":0}`
	got, ok := report(fmt.Sprintf(rows, base), false, "", rules, reportContext{base: base, invalid: "invalid"})
	if !ok || got.Count != 2 || got.Items[1].Path != "two/b.txt" {
		t.Fatal(got, ok)
	}
}

func TestMoveUsesDirectoryAtActionTime(t *testing.T) {
	base := t.TempDir()
	rules := []rule{{Locations: []string{"."}, Actions: []map[string]string{{"move": "archive.bin"}, {"rename": "temp.txt"}, {"move": "archive.bin/final.bin"}}}}
	if err := validateRulePaths(config{Rules: rules}, base, rules); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(base, "archive.bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"path":"a.txt","sender":"move","msg":"Move to %[1]s/archive.bin"}
{"type":"MSG","rule_nr":0,"path":"%[1]s/archive.bin","sender":"rename","msg":"Renaming to temp.txt"}
{"type":"MSG","rule_nr":0,"path":"%[1]s/temp.txt","sender":"move","msg":"Move to %[1]s/archive.bin/final.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	got, ok := report(fmt.Sprintf(rows, base), false, "", rules, reportContext{base: base, invalid: "invalid"})
	if !ok || got.Count != 1 || !strings.HasSuffix(got.Items[0].Message, "/archive.bin/final.bin") {
		t.Fatal(got, ok)
	}
}

func TestInvalidErrorDetailDoesNotChangeIdentity(t *testing.T) {
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"info","sender":"rename","path":"one/a.txt","msg":"Renaming to done.bin"}
{"type":"MSG","rule_nr":0,"level":"error","sender":"rename","path":"one/a.txt","msg":%s}
{"type":"MSG","rule_nr":0,"level":"info","sender":"rename","path":"two/b.txt","msg":"Renaming to done.bin"}
{"type":"REPORT","success_count":1,"error_count":1}`
	rules := []rule{{Locations: []string{"one", "two"}, Actions: []map[string]string{{"rename": "done.bin"}}}}
	for _, value := range []string{`{"reason":"hidden"}`, `["hidden"]`, `13`, `true`, `false`, `null`} {
		got, ok := report(fmt.Sprintf(rows, value), false, "", rules, reportContext{invalid: "invalid"})
		if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[0].Path != "one/a.txt" || got.Items[0].Err != "invalid" || got.Items[1].Path != "two/b.txt" || got.Items[1].Err != "" || len(got.Lines) != 2 || strings.Contains(got.Lines[0], "Renaming") {
			t.Errorf("%s: %+v ok=%v", value, got, ok)
		}
	}
}
