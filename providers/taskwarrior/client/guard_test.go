package client

import "testing"

func TestLeaks(t *testing.T) {
	for text, want := range map[string]bool{
		"1 + rc.sync.encryption_secret": true, `project:"rc.sync.gcp.credential_path"`: true, "rc:x.password": true,
		"rc.weekstart": false, "marchand password": false, "project:Secret": false, "arc.secret": false,
	} {
		if leaks(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

func TestQuoted(t *testing.T) {
	for text, want := range map[string]string{
		`"all"`: `'"all"'`, `'all'`: `"'all'"`, `say "x"`: `say "x"`, `"`: `"`, `"a\"`: `"a\"`, "a": "a",
	} {
		if got := quoted(text); got != want {
			t.Errorf("%s: got %s", text, got)
		}
	}
}

// TestMine keeps the changes of the rehearsal, and leaves out those of another program.
func TestMine(t *testing.T) {
	task := func(id, text, status string) Task { return Task{"uuid": id, "description": text, "status": status} }
	before := map[string]Task{"a": task("a", "one", "pending"), "b": task("b", "two", "pending"), "c": task("c", "three", "pending")}
	tried := compare(before, map[string]Task{"a": task("a", "one", "deleted"), "b": before["b"], "c": before["c"], "x": task("x", "new", "pending")})
	after := map[string]Task{
		"a": task("a", "one", "deleted"), "b": task("b", "changed elsewhere", "pending"),
		"y": task("y", "new", "pending"), "z": task("z", "added elsewhere", "pending"),
	}
	d := mine(before, after, tried)
	if d.Added != 1 || d.Changed != 1 || d.Removed != 0 || d.dropped != 1 || len(d.UUIDs) != 2 || d.UUIDs[0] != "a" || d.UUIDs[1] != "y" {
		t.Fatalf("got %+v", d)
	}
}

func TestAltered(t *testing.T) {
	has := Task{"note": `"q"`, "description": "milk now", "project": "Home", "annotations": []any{map[string]any{"description": "note"}}}
	for name, tc := range map[string]struct {
		verb string
		want Mods
		good bool
	}{
		"same": {"add", Mods{Text: " milk now "}, true}, "other": {"modify", Mods{Text: `"milk now"`}, false},
		"end": {"append", Mods{Text: "now"}, true}, "start": {"prepend", Mods{Text: "now"}, false},
		"note": {"annotate", Mods{Text: "note"}, true}, "no note": {"annotate", Mods{Text: "milk now"}, false},
		"project": {"add", Mods{Values: map[string]string{"project": "Work"}}, false}, "set": {"add", Mods{Set: []string{`note="q"`}}, true}, "other set": {"add", Mods{Set: []string{`note="z"`}}, false},
		"removal": {"denotate", Mods{Text: "x"}, true},
	} {
		if (tc.want.altered(tc.verb, has) == nil) != tc.good {
			t.Errorf("%s: want %v", name, tc.good)
		}
	}
}
