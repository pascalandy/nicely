package buku

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestWrites checks the exact call of buku, the answer, and the database in both modes.
func TestWrites(t *testing.T) {
	renamed := strings.Replace(one, `"old"`, `"new"`, 1)
	for name, tc := range map[string]struct {
		path  string
		args  []string
		opts  flags
		env   flags
		calls string
		data  fields
	}{
		"add": {
			"add",
			[]string{"https://example.com/b"},
			flags{"title": "B"},
			flags{"AFTER": "[" + one + "," + two + "]"},
			"--offline --add=https://example.com/b --title=B --comment=",
			fields{"count": 1, "total": 2, "created": false},
		},
		"add tags": {
			"add",
			[]string{"https://example.com/b"},
			flags{"title": "B", "tag": "Zoo|a b|zoo"},
			flags{"AFTER": "[" + one + "," + strings.Replace(two, `"tags":""`, `"tags":"a b,zoo"`, 1) + "]"},
			"--offline --add=https://example.com/b --title=B --comment= --tag=,a b,zoo",
			fields{"count": 1, "total": 2},
		},
		"update URL": {
			"update",
			[]string{"1"},
			flags{"url": "https://example.com/b", "title": "B"},
			flags{"AFTER": "[" + strings.NewReplacer("/a", "/b", `"A"`, `"B"`).Replace(one) + "]"},
			"-u 1 --url=https://example.com/b --title=B",
			fields{"count": 1, "total": 1},
		},
		"update": {
			"update",
			[]string{"1"},
			flags{"title": "", "note": "-x"},
			flags{"AFTER": "[" + strings.NewReplacer(`"A"`, `null`, `"n"`, `"-x"`).Replace(one) + "]"},
			"-u 1 --title= --comment=-x",
			fields{"count": 1, "total": 1},
		},
		"add a tag": {
			"update",
			[]string{"1"},
			flags{"add-tag": "-X"},
			flags{"AFTER": "[" + strings.Replace(one, `"old"`, `"-x,old"`, 1) + "]"},
			"-u 1 --tag + ,-x",
			fields{"count": 1},
		},
		"clear tags": {
			"update",
			[]string{"1"},
			flags{"clear-tags": "true"},
			flags{"AFTER": "[" + strings.Replace(one, `"old"`, `""`, 1) + "]"},
			"-u 1 --tag - ,old",
			fields{"count": 1, "total": 1},
		},
		"take off a tag": {
			"update",
			[]string{"1"},
			flags{"remove-tag": "old"},
			flags{"AFTER": "[" + strings.Replace(one, `"old"`, `""`, 1) + "]"},
			"-u 1 --tag - ,old",
			fields{"count": 1},
		},
		"set the same tag": {"update", []string{"1"}, flags{"tag": "OLD"}, flags{"AFTER": "[" + one + "]"}, "-u 1 --tag=,old", fields{"count": 0, "total": 1}},
		"remove":           {"remove", []string{"1"}, flags{"force": "true"}, nil, "-d 1", fields{"count": 1, "total": 0}},
		"rename":           {"tag rename", []string{"OLD", "new"}, nil, flags{"AFTER": "[" + renamed + "]"}, "--replace old  new", fields{"count": 1, "merged": false}},
	} {
		t.Run(name, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "log")
			env := flags{"LOG": log}
			for key, value := range tc.env {
				env[key] = value
			}
			fakeTool(t, "", env)
			dir := folder(t)
			call := request(t, dir, tc.path, tc.args, tc.opts)
			call.Flags["dry-run"] = "true"
			before := state(t, dir)
			for _, dry := range []bool{true, false} {
				v, data := run(t, call)
				if v.Exit != 0 {
					t.Fatalf("dry %v: %+v", dry, v)
				}
				for key, want := range tc.data {
					if data[key] != want {
						t.Errorf("dry %v: %s is %v, want %v", dry, key, data[key], want)
					}
				}
				if same := dry || tc.data["count"] == 0; (state(t, dir) == before) != same {
					t.Errorf("dry %v: wrong state of the folder", dry)
				}
				delete(call.Flags, "dry-run")
			}
			raw, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			writes := slices.DeleteFunc(strings.Split(strings.TrimSpace(string(raw)), "\n"), func(line string) bool { return strings.HasPrefix(line, "-p") })
			// One rehearsal for the dry run, then a rehearsal and the write itself.
			if want := []string{tc.calls, tc.calls, tc.calls}; !slices.Equal(writes, want) {
				t.Errorf("calls %q, want %q", writes, want)
			}
		})
	}
}

func TestImport(t *testing.T) {
	merged := strings.Replace(one, `"old"`, `"news,old"`, 1)
	known := strings.NewReplacer(`"A"`, `"Other"`, `"old"`, `"news"`).Replace(one)
	for kind, after := range map[string]string{"html": merged, "db": one} {
		fakeTool(t, "", flags{"CONTENTS": "[" + known + "," + two + "]", "AFTER": "[" + after + "," + two + "]"})
		dir := folder(t)
		v, data := run(t, request(t, dir, "import", []string{"$D/in.html"}, flags{"format": kind}))
		updated := 0
		if kind == "html" {
			updated = 1
		}
		if v.Exit != 0 || data["found"] != 2 || data["added"] != 1 || data["updated"] != updated || data["total"] != 2 {
			t.Errorf("%s: %+v %v", kind, v, data)
		}
	}
}

func TestClearUntagged(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	fakeTool(t, "", flags{"LOG": log})
	dir := folder(t)
	put(t, dir, "b.db", schema+"["+strings.Replace(one, `"old"`, `""`, 1)+"]\n")
	before := state(t, dir)
	for _, dry := range []string{"true", "false"} {
		v, data := run(t, request(t, dir, "update", []string{"1"}, flags{"clear-tags": "true", "dry-run": dry}))
		if v.Exit != 0 || data["count"] != 0 || data["total"] != 1 || state(t, dir) != before {
			t.Fatalf("dry %s: %+v %v", dry, v, data)
		}
	}
	calls, err := os.ReadFile(log)
	if err != nil || strings.Contains(string(calls), "-u") {
		t.Fatalf("unexpected update: %s (%v)", calls, err)
	}
}

func TestClearRefusals(t *testing.T) {
	for _, flag := range []string{"title", "note", "url", "tag", "add-tag", "remove-tag"} {
		t.Run(flag, func(t *testing.T) {
			fakeTool(t, "", nil)
			dir := folder(t)
			refuses(t, request(t, dir, "update", []string{"1"}, flags{"clear-tags": "true", flag: "x"}), usage, dir)
		})
	}
	fakeTool(t, "", nil)
	dir := folder(t)
	refuses(t, request(t, dir, "update", []string{"1", "2"}, flags{"clear-tags": "true"}), usage, dir)
}
