package live

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pascalandy/nicely/tools/cmd/distill/records"
)

// Each committed plan must pass the checks that need no manifest, so an edit of a plan has an offline reader.
func TestCommittedPlans(t *testing.T) {
	files, err := filepath.Glob("../../../../providers/*/live.json")
	must(t, err)
	if len(files) == 0 {
		t.Fatal("no committed live plan")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		must(t, err)
		plan, err := decodePlan(data)
		fixtures, cases := plan.Fixtures, plan.Cases
		if err != nil || len(cases) == 0 {
			t.Fatalf("%s: %v", file, err)
		}
		if err := errors.Join(checkFixtures(fixtures), checkModels(plan.Models, fixtures, cases)); err != nil {
			t.Errorf("%s: %v", file, err)
		}
		for _, dir := range plan.Settings {
			if !slices.Contains(settingsDirs, dir) {
				t.Errorf("%s: unknown settings %q", file, dir)
			}
		}
		if _, _, err := plan.Limits.effective(); err != nil {
			t.Errorf("%s: %v", file, err)
		}
		ids, keys := map[string]bool{}, map[string]bool{}
		for _, c := range cases {
			if !records.IsID(c.ID) || ids[c.ID] || len(c.Assertions) == 0 {
				t.Errorf("%s: invalid, duplicate or empty case %q", file, c.ID)
			}
			ids[c.ID] = true
			for _, a := range c.Assertions {
				key := a.Job + "/" + a.ID
				if !records.IsID(a.Job) || !records.IsID(a.ID) || keys[key] {
					t.Errorf("%s: invalid or duplicate assertion %s", file, key)
				}
				keys[key] = true
				if err := checkAssertion(a, fixtures); err != nil {
					t.Errorf("%s: %s: %v", file, key, err)
				}
			}
		}
	}
}

func TestPlanIsOneValue(t *testing.T) {
	const plan = `{"Cases":[{"ID":"a","Assertions":[]}]}`
	if pinned, err := decodePlan([]byte(plan + "\n")); err != nil || len(pinned.Cases) != 1 {
		t.Fatalf("refused a plan: %v", err)
	}
	for _, more := range []string{"garbage", `{"Cases":[]}`, "[]", `"x"`} {
		if _, err := decodePlan([]byte(plan + more)); err == nil {
			t.Errorf("accepted content after the plan: %s", more)
		}
	}
	for _, bad := range []string{"", "{", `{"Other":1}`} {
		if _, err := decodePlan([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestFixturePaths(t *testing.T) {
	for name, want := range map[string]bool{
		"two.pdf": true, "Alien (1979)/Alien (1979).mkv": true, "out/_resources/": true, "a/b.pdf": true, ".data/a/b": true, "empty/": true, "a/empty/": true,
		"": false, "/": false, "/a": false, "a//b": false, "a//": false, "./a": false, "a/./b": false,
		"../a": false, "a/../b": false, "a/..": false, "a/../": false, "..": false, "../": false, "a/-b": false, "a/ b": false, "a /b": false, "a (1)/../b": false, "a\\b": false, "a\n/b": false,
	} {
		if err := checkFixtures(map[string][]byte{name: nil}); (err == nil) != want {
			t.Errorf("%q: %v", name, err)
		}
	}
	if checkFixtures(map[string][]byte{"empty/": {1}}) == nil {
		t.Error("accepted bytes in a folder")
	}
	// One name is a file or a folder, in the fixtures and between the fixtures and the results.
	for _, names := range [][]string{{"a", "a/b"}, {"a", "a/"}, {"a/b", "a/b/c/d"}} {
		if checkPaths(names) == nil || checkPaths([]string{names[1], names[0]}) == nil {
			t.Errorf("accepted %q", names)
		}
		a := Assertion{Args: []string{"read", "--json"}, Expected: Outcome{Files: map[string]File{names[1]: {Exists: true}}}}
		if checkAssertion(a, map[string][]byte{names[0]: nil}) == nil {
			t.Errorf("accepted the result %q beside the fixture %q", names[1], names[0])
		}
	}
	must(t, checkPaths([]string{"a/", "a/b", "a/c/d", "ab"}))
}

func TestFixtureName(t *testing.T) {
	for name, want := range map[string]bool{
		"two.pdf": true, "a b.txt": true, "Alien (1979)": true, "a  b": true, "_resources": true, "_a (1)": true, "a_": true, "a.": true,
		" a": false, "a ": false, " ": false, "_": false, "__a": false, "_.a": false, "._a": false, "_-a": false, "_ a": false, "(a)": false, "- a": false,
		"a\tb": false, "a\x00b": false, "a\rb": false, "a\x7fb": false, "a\\b": false, "a (1)/b": false, "a\u00a0b": false, "\u00e9": false, "a:b": false, "a*": false,
		"a-b_c.1": true, ".ignore": true, ".hidden.txt": true,
		"": false, ".": false, "..": false, "..a": false, ".-a": false, "-a": false,
		"a/b": false, "./a": false, "../a": false, ".a/b": false, "a\n": false,
	} {
		if got := fixtureName.MatchString(name); got != want {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}
