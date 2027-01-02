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
