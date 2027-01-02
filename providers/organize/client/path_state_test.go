package client

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestNumberedRenameKeepsPreexistingSiblings(t *testing.T) {
	for _, order := range [][]string{{"b 2.txt", "b 4.txt", "b 3.txt"}, {"b 3.txt", "b 4.txt", "b 2.txt"}} {
		p := workingPaths{entries: pathEntries{"a.txt": false, "b.txt": false, "b 2.txt": false, "b 4.txt": false}}
		p.relocate("/work", "a.txt", "b.txt", true)
		for _, name := range order {
			if !p.file(name) {
				t.Errorf("order %v lost %q", order, name)
			}
			p.relocate("/work", name, filepath.Join("out", name), false)
		}
		if len(p.numbered) != 0 || !p.file("b.txt") {
			t.Fatal(p)
		}
	}
}

func TestFailedMoveCreatesOnlyObservedParents(t *testing.T) {
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"info","sender":"move","path":"one/a.txt","msg":"Move to %[1]s/archive.bin/first.txt"}
{"type":"MSG","rule_nr":0,"level":"error","sender":"move","path":"one/a.txt","msg":"Permission denied"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"two/b.txt","msg":"Move to %[1]s/archive.bin/b.txt"}
{"type":"REPORT","success_count":1,"error_count":1}`
	for _, created := range []bool{false, true} {
		base := t.TempDir()
		rules := []rule{{Locations: []string{"one"}, Actions: []map[string]string{{"move": "archive.bin/first.txt"}}}, {Locations: []string{"two"}, Actions: []map[string]string{{"move": "archive.bin"}}}}
		if err := validateRulePaths(config{Rules: rules}, base, rules); err != nil {
			t.Fatal(err)
		}
		if created {
			if err := os.Mkdir(filepath.Join(base, "archive.bin"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		got, ok := report(fmt.Sprintf(rows, base), false, "", rules, reportContext{base: base, invalid: "invalid"})
		if ok != created || created && (got.Count != 1 || got.ErrorCount != 1 || len(got.Items) != 2 || got.Items[1].Path != "two/b.txt") {
			t.Errorf("created %v: %+v ok=%v", created, got, ok)
		}
	}
}

func TestPreparationTracksVacatedPathsInOrder(t *testing.T) {
	for _, loc := range []string{"one/a.txt", "one"} {
		for _, tc := range []struct {
			action, target string
			want           bool
		}{
			{"rename", "temp.txt", true}, {"move", "one/temp.txt", true}, {"rename", "a.txt", false}, {"move", "one/a.txt", false},
		} {
			base := t.TempDir()
			if err := os.Mkdir(filepath.Join(base, "one"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(base, "one/a.txt"), []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}
			cfg := config{Rules: []rule{{Locations: []string{loc}, Actions: []map[string]string{{tc.action: tc.target}, {"move": "one/a.txt/final.bin"}}}}}
			if err := validateRulePaths(cfg, base, cfg.Rules); (err == nil) != tc.want {
				t.Errorf("%s %v: %v", loc, tc, err)
			}
		}
	}
}

func TestDirectoryScanPreservesNumberedSiblings(t *testing.T) {
	for _, locations := range [][]string{{"."}, {"b.txt", "b 2.txt", "b 3.txt"}} {
		base := t.TempDir()
		for _, name := range []string{"a.txt", "b.txt", "b 2.txt"} {
			if err := os.WriteFile(filepath.Join(base, name), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		rules := []rule{{Locations: []string{"a.txt"}, Actions: []map[string]string{{"rename": "b.txt"}}}, {Locations: locations, Actions: []map[string]string{{"move": "b 3.txt"}}}}
		if err := validateRulePaths(config{Rules: rules}, base, rules); err != nil {
			t.Fatal(err)
		}
		p := rules[0].paths
		p.relocate(base, "a.txt", "b.txt", true)
		p.relocate(base, "b 2.txt", "b 3 2.txt", false)
		if !p.file("b 3.txt") {
			t.Errorf("%v lost new sibling", locations)
		}
	}
}

func TestNumberedLeadingDots(t *testing.T) {
	for name, next := range map[string]string{".env": ".env 2", "..env": "..env 2", "...env.cfg": "...env 2.cfg", "...env.tar.gz": "...env.tar 2.gz"} {
		m := match{next: name, numbered: true}
		e := event{Sender: "copy", Path: "a", Msg: "Copy to /stage/" + next}
		if _, ok := destination(e, name, "/work", "/stage", true, pathEntries{name: false}); !ok || !m.follows(next) {
			t.Errorf("%q should allow %q", name, next)
		}
	}
}

func TestFailedMoveFollowedByExplicitSource(t *testing.T) {
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"info","sender":"move","path":"a.txt","msg":"Move to %[1]s/first.txt"}
{"type":"MSG","rule_nr":0,"level":"error","sender":"move","path":"a.txt","msg":"Permission denied"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"first.txt","msg":"Move to %[1]s/second.txt"}
{"type":"REPORT","success_count":1,"error_count":1}`
	base := t.TempDir()
	rules := []rule{{Locations: []string{"a.txt"}, Actions: []map[string]string{{"move": "first.txt"}}}, {Locations: []string{"first.txt"}, Actions: []map[string]string{{"move": "second.txt"}}}}
	if err := os.WriteFile(filepath.Join(base, "a.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateRulePaths(config{Rules: rules}, base, rules); err != nil {
		t.Fatal(err)
	}
	got, ok := report(fmt.Sprintf(rows, base), false, "", rules, reportContext{base: base, invalid: "invalid"})
	if !ok || got.Count != 1 || got.ErrorCount != 1 || !rules[0].paths.file("a.txt") || rules[0].paths.file("first.txt") {
		t.Fatalf("%+v %v", got, ok)
	}
}

func TestPathTransitionsUseSelectedRules(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "busy.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	move := rule{Tags: []string{"blue"}, Locations: []string{"busy.txt"}, Actions: []map[string]string{{"move": "saved.txt"}}}
	child := rule{Tags: []string{"blue"}, Locations: []string{"two"}, Actions: []map[string]string{{"copy": "busy.txt/child.bin"}}}
	red := rule{Tags: []string{"red"}, Locations: []string{"one"}, Actions: []map[string]string{{"copy": "ok.bin"}}}
	for _, rules := range [][]rule{{move, child, red}, {red, move, child}, {child, move, red}} {
		for _, tag := range []string{"red", "blue", ""} {
			active := activeRules(rules, tag)
			invalid := tag != "red" && rules[0].Actions[0]["copy"] == "busy.txt/child.bin"
			if err := validateRulePaths(config{Rules: rules}, base, active); (err != nil) != invalid {
				t.Errorf("%q %v: %v", tag, rules, err)
			}
		}
	}
}

func TestMoveErrorBeforeAnnouncementObservesParent(t *testing.T) {
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"level":"error","sender":"move","path":"one/a.txt","msg":"File name too long"}
{"type":"MSG","rule_nr":1,"sender":"move","path":"two/b.txt","msg":"Move to %s/archive.bin/b.txt"}
{"type":"REPORT","success_count":1,"error_count":1}`
	for _, created := range []bool{true, false} {
		base := t.TempDir()
		rules := []rule{{Locations: []string{"one"}, Actions: []map[string]string{{"move": "archive.bin/long/test.txt"}}}, {Locations: []string{"two"}, Actions: []map[string]string{{"move": "archive.bin"}}}}
		if err := validateRulePaths(config{Rules: rules}, base, rules); err != nil {
			t.Fatal(err)
		}
		if created {
			if err := os.Mkdir(filepath.Join(base, "archive.bin"), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		got, ok := report(fmt.Sprintf(rows, base), false, "", rules, reportContext{base: base, invalid: "invalid"})
		if ok != created || created && (got.Count != 1 || got.ErrorCount != 1 || got.Items[0].Err == "" || got.Items[1].Path != "two/b.txt") {
			t.Errorf("created %v: %+v %v", created, got, ok)
		}
	}
}

func TestSpaceFilenameIsNotEmpty(t *testing.T) {
	const rows = `{"type":"START","simulate":false}
{"type":"MSG","rule_nr":0,"sender":"move","path":"%s","msg":"Move to /work/kept.txt"}
{"type":"REPORT","success_count":1,"error_count":0}`
	rules := []rule{{Locations: []string{"."}, Actions: []map[string]string{{"move": "kept.txt"}}}}
	for _, name := range []string{"", " "} {
		got, ok := report(fmt.Sprintf(rows, name), false, "", rules, reportContext{base: "/work"})
		if ok != (name != "") || ok && (got.Count != 1 || got.Items[0].Path != name) {
			t.Errorf("%q: %+v %v", name, got, ok)
		}
	}
}

func TestRenameChecksDirectoryAfterMove(t *testing.T) {
	for _, dir := range []string{"one", "two"} {
		base := t.TempDir()
		for _, sub := range []string{"one", "two"} {
			if err := os.Mkdir(filepath.Join(base, sub), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(base, "one/a.txt"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("../one/a.txt", filepath.Join(base, dir, "done.bin")); err != nil {
			t.Fatal(err)
		}
		rules := []rule{{Locations: []string{"one/a.txt"}, Actions: []map[string]string{{"move": "two"}, {"rename": "done.bin"}}}}
		if err := validateRulePaths(config{Rules: rules}, base, rules); (err != nil) != (dir == "two") {
			t.Errorf("link in %s: %v", dir, err)
		}
	}
}
