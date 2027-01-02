package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/i18n"
)

func testPrinter(t *testing.T) *i18n.Printer {
	t.Helper()
	b, err := i18n.Load(i18n.Locales(), os.DirFS("../locales"))
	if err != nil {
		t.Fatal(err)
	}
	return b.Printer("en")
}

func TestCopyPublicationResults(t *testing.T) {
	for _, second := range []string{"x.bin.txt", "blocked/out.txt"} {
		t.Run(second, func(t *testing.T) {
			dir := t.TempDir()
			stage := filepath.Join(dir, ".ncly-organize-test")
			if err := os.MkdirAll(filepath.Join(stage, "blocked"), 0o700); err != nil {
				t.Fatal(err)
			}
			for path, data := range map[string]string{"x.bin": "old", "blocked": "file", ".ncly-organize-test/x.bin": "first", ".ncly-organize-test/" + second: "second"} {
				if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			items := []Item{{Path: "a", Message: "Copy to " + filepath.Join(stage, "x.bin")}, {Path: "b", Message: "Copy to " + filepath.Join(stage, second)}}
			lines := []string{"temp.txt: " + items[0].Message, "b: " + items[1].Message}
			res := Result{Count: 2, Lines: lines, Items: items, copies: []stagedCopy{{rel: "x.bin"}, {rel: second, line: 1, item: 1}}}
			res.publishCopies(stage, testPrinter(t))
			if lines[0] != "temp.txt: "+items[0].Message || items[0].Message != "Copy to "+filepath.Join(dir, "x 2.bin") {
				t.Fatal(items)
			}
			if second == "x.bin.txt" {
				if res.ErrorCount != 0 || res.Count != 2 || items[1].Message != "Copy to "+filepath.Join(dir, second) || lines[1] != "b: "+items[1].Message {
					t.Fatal(items, lines, res)
				}
			} else if res.ErrorCount != 1 || res.Count != 1 || items[1].Err == "" || items[0].Err != "" {
				t.Fatal(res)
			}
		})
	}
}

func TestRenameConflictDoesNotClaimOriginalName(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"path":"a.txt","sender":"conflict","msg":"\"dest.bin\" already exists! (Conflict mode is \"rename_new\")"}
{"type":"MSG","rule_nr":0,"path":"a.txt","sender":"rename","msg":"Renaming to dest.bin"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{{Actions: []map[string]string{{"rename": "dest.bin"}}}}
	got, ok := report(events, false, "", rules, reportContext{conflict: "inspect", invalid: "invalid"})
	if !ok || len(got.Items) != 1 || got.Items[0].Message != "inspect" || len(got.Lines) != 2 || got.Lines[1] != "a.txt: inspect" {
		t.Fatal(got)
	}
}

func TestStagedCopyErrorUsesPublicDestination(t *testing.T) {
	const events = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"path":"b.csv","sender":"copy","level":"error","msg":"File exists: '/work/.ncly-organize-42/dest.txt'"}
{"type":"REPORT","success_count":0,"error_count":1}`
	rules := []rule{{Actions: []map[string]string{{"copy": "dest.txt/out.csv"}}}}
	got, ok := report(events, false, "/work/.ncly-organize-42", rules, reportContext{conflict: "inspect", invalid: "invalid"})
	const detail = "File exists: '/work/dest.txt'"
	if !ok || len(got.Lines) != 1 || got.Lines[0] != "b.csv: "+detail || len(got.Items) != 1 || got.Items[0].Err != detail {
		t.Fatal(got)
	}
}

func TestActionMustFollowRuleSequence(t *testing.T) {
	const start = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to temp.txt"}
`
	const end = `
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "temp.txt"}, {"copy": "out.bin"}}},
		{Actions: []map[string]string{{"move": "other.bin"}, {"copy": "out.bin"}}},
	}
	stage := t.TempDir()
	target := filepath.Join(stage, "out.bin")
	if err := os.WriteFile(target, []byte("alpha"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		fields string
		valid  bool
	}{
		{`"rule_nr":0,"sender":"copy"`, true},
		{`"rule_nr":0,"sender":"Copy"`, false},
		{`"rule_nr":0,"sender":"move"`, false},
		{`"rule_nr":0`, false},
		{`"rule_nr":1,"sender":"copy"`, false},
		{`"sender":"copy"`, false},
	} {
		msg := `{"type":"MSG","path":"temp.txt","msg":"Copy to ` + target + `",` + tc.fields + `}`
		got, ok := report(start+msg+end, false, stage, rules, reportContext{conflict: "inspect", invalid: "invalid"})
		if ok != tc.valid || (!ok && got.Count != 0) {
			t.Fatalf("%s: got %+v, ok=%v", tc.fields, got, ok)
		}
	}
}

func TestBrokenChainDoesNotBecomeAnotherMatch(t *testing.T) {
	const text = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"a.txt","msg":"Renaming to temp.txt"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"temp.txt","msg":"Move to unverified.bin"}
{"type":"MSG","rule_nr":2,"sender":"rename","path":"b.csv","msg":"Renaming to r.csv"}
{"type":"REPORT","success_count":2,"error_count":0}`
	rules := []rule{
		{Actions: []map[string]string{{"rename": "temp.txt"}, {"move": "unverified.bin"}}},
		{Actions: []map[string]string{{"move": "unverified.bin"}}},
		{Actions: []map[string]string{{"rename": "r.csv"}}},
	}
	got, ok := report(text, false, "", rules, reportContext{invalid: "unknown"})
	if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[0].Err != "unknown" || got.Items[1].Path != "b.csv" {
		t.Fatal(got)
	}
}

func TestIndependentFileUnderSingleActionRule(t *testing.T) {
	const text = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"Wrong","path":"a.txt","msg":"Bad event"}
{"type":"MSG","rule_nr":0,"sender":"rename","path":"b.txt","msg":"Renaming to out.txt"}
{"type":"REPORT","success_count":1,"error_count":1}`
	rules := []rule{{Actions: []map[string]string{{"rename": "out.txt"}}}}
	got, ok := report(text, false, "", rules, reportContext{invalid: "unknown"})
	if ok || got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[0].Err != "unknown" || got.Items[1].Path != "b.txt" {
		t.Fatal(got)
	}
}

func TestPublicationReservesNumberedParents(t *testing.T) {
	for _, reverse := range []bool{true, false} {
		base := t.TempDir()
		stage := filepath.Join(base, ".ncly-organize-test")
		const child = "dest 2.bin/nested/child.txt"
		if err := os.MkdirAll(filepath.Join(stage, filepath.Dir(child)), 0o700); err != nil {
			t.Fatal(err)
		}
		for path, data := range map[string]string{filepath.Join(base, "dest.bin"): "old", filepath.Join(stage, "dest.bin"): "first", filepath.Join(stage, child): "second"} {
			if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		names := []string{"dest.bin", child}
		if reverse {
			names[0], names[1] = names[1], names[0]
		}
		res := Result{Count: 2, Items: make([]Item, 2), Lines: make([]string, 2)}
		for i, name := range names {
			res.copies = append(res.copies, stagedCopy{rel: name, item: i, line: i})
		}
		res.publishCopies(stage, testPrinter(t))
		if res.Count != 2 || res.ErrorCount != 0 {
			t.Fatal(res)
		}
		for path, want := range map[string]string{"dest.bin": "old", "dest 3.bin": "first", child: "second"} {
			if data, err := os.ReadFile(filepath.Join(base, path)); err != nil || string(data) != want {
				t.Errorf("%s: %q %v", path, data, err)
			}
		}
	}
}

func TestRootDestinationIsDirectory(t *testing.T) {
	for _, path := range []string{".", "./.", "././."} {
		if got := requestedPath(path, "sub/a.txt", nil); got != "a.txt" {
			t.Errorf("%q: %q", path, got)
		}
	}
}

func TestPartialMoveBeforeNumberedRename(t *testing.T) {
	for _, order := range [][]string{{"b 2.txt", "b 3.txt"}, {"b 3.txt", "b 2.txt"}} {
		p := &workingPaths{entries: pathEntries{"b.txt": false}}
		p.failedMove("b 2.txt")
		p.relocate("/work", "c.txt", "b.txt", true)
		for _, src := range order {
			if !sourceInRule(src, rule{Locations: []string{src}, paths: p}) {
				t.Errorf("lost %s in %v", src, order)
			}
			p.relocate("/work", src, filepath.Join("out", src), false)
		}
		if len(p.numbered) != 0 || len(p.partial) != 0 {
			t.Fatal(p)
		}
	}
}

func TestCopyNumberingSkipsOtherDestinations(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := root.Mkdir("stage", 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{"dest.bin": "keep", "stage/dest.bin": "first", "stage/dest 2.bin": "second"} {
		if err := root.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reserved := pathEntries{"dest.bin": false, "dest 2.bin": false, "dest 3.bin": true}
	for _, tc := range []struct{ src, want string }{{"dest.bin", "dest 4.bin"}, {"dest 2.bin", "dest 2.bin"}} {
		if got, err := publishCopy(root, "stage", tc.src, 4, reserved); err != nil || got != tc.want {
			t.Errorf("%s: got %s, %v", tc.src, got, err)
		}
	}
}
