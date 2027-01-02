package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExplicitFileLocation(t *testing.T) {
	for _, action := range []string{"rename", "move", "copy"} {
		t.Run(action, func(t *testing.T) {
			base := t.TempDir()
			dir := filepath.Join(base, "sub")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(dir, "a.txt")
			if err := os.WriteFile(src, []byte("alpha"), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := config{Rules: []rule{{Locations: []string{"sub/a.txt"}, Actions: []map[string]string{{action: "out.bin"}}}}}
			if err := validateRulePaths(cfg, base, cfg.Rules); err != nil {
				t.Fatal(err)
			}
			if action != "copy" {
				dest := filepath.Join(base, "out.bin")
				if action == "rename" {
					dest = filepath.Join(dir, "out.bin")
				}
				if err := os.Rename(src, dest); err != nil {
					t.Fatal(err)
				}
			}
			r := cfg.Rules[0]
			if !sourceInRule("sub/a.txt", r) || sourceInRule("sub/b.txt", r) || sourceInRule("sub/a.txt/child", r) {
				t.Fatal("file location must match only the original file")
			}
		})
	}
}

func TestExplicitRenameChecksSibling(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "a.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(base, "out.bin")); err != nil {
		t.Fatal(err)
	}
	cfg := config{Rules: []rule{{Locations: []string{"a.txt"}, Actions: []map[string]string{{"rename": "out.bin"}}}}}
	if validateRulePaths(cfg, base, cfg.Rules) == nil {
		t.Fatal("accepted a symlink destination")
	}
}

func TestFailedCopyReservesOnlyCreatedFolders(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"copy","level":"info","path":"one/meta.txt","msg":"Copy to %[1]s/archive/report/meta.txt"}
{"type":"MSG","rule_nr":0,"sender":"copy","level":"error","path":"one/meta.txt","msg":"Permission denied"}
{"type":"MSG","rule_nr":1,"sender":"conflict","path":"two/report","msg":"\"%[1]s/archive/report\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":1,"sender":"copy","path":"two/report","msg":"Copy to %[1]s/archive/report %[2]d"}
{"type":"MSG","rule_nr":2,"sender":"copy","path":"three/n.txt","msg":"Copy to %[1]s/out.txt"}
{"type":"REPORT","success_count":2,"error_count":1}`
	rules := []rule{{Actions: []map[string]string{{"copy": "archive/report"}}}, {Actions: []map[string]string{{"copy": "archive"}}}, {Actions: []map[string]string{{"copy": "out.txt"}}}}
	for _, tc := range []struct {
		created bool
		number  int
		want    bool
	}{{true, 2, true}, {false, 2, false}, {true, 3, false}} {
		stage := t.TempDir()
		if tc.created {
			if err := os.MkdirAll(filepath.Join(stage, "archive/report"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		got, ok := report(fmt.Sprintf(events, stage, tc.number), false, stage, rules, reportContext{base: filepath.Dir(stage), invalid: "invalid"})
		if ok != tc.want || ok && (got.Count != 2 || got.ErrorCount != 1 || len(got.copies) != 2 || got.copies[0].rel != "archive/report 2" || got.Items[0].Err == "") {
			t.Errorf("%+v: %+v ok=%v", tc, got, ok)
		}
	}
}

func TestEmptyFailureReplacesAnnouncement(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"info","sender":"rename","path":"one/a.txt","msg":"Renaming to done.bin"}
{"type":"MSG","rule_nr":0,"level":"error","sender":"rename","path":"one/a.txt"%s}
{"type":"MSG","rule_nr":0,"level":"info","sender":"rename","path":"two/b.txt","msg":"Renaming to done.bin"}
{"type":"REPORT","success_count":1,"error_count":1}`
	rules := []rule{{Locations: []string{"one", "two"}, Actions: []map[string]string{{"rename": "done.bin"}}}}
	for _, detail := range []string{`,"msg":""`, `,"msg":" "`, ""} {
		got, ok := report(fmt.Sprintf(events, detail), false, "", rules, reportContext{invalid: "invalid"})
		if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[0].Err != "invalid" || got.Items[1].Path != "two/b.txt" || strings.Contains(got.Lines[0], "Renaming") {
			t.Errorf("%+v ok=%v", got, ok)
		}
	}
}
