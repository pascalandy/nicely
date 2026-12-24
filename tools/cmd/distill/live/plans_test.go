package live

import (
	"os"
	"path/filepath"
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
		fixtures, cases, err := decodePlan(data)
		if err != nil || len(cases) == 0 {
			t.Fatalf("%s: %v", file, err)
		}
		for name := range fixtures {
			if !fixtureName.MatchString(name) {
				t.Errorf("%s: invalid fixture name %q", file, name)
			}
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
	if _, cases, err := decodePlan([]byte(plan + "\n")); err != nil || len(cases) != 1 {
		t.Fatalf("refused a plan: %v", err)
	}
	for _, more := range []string{"garbage", `{"Cases":[]}`, "[]", `"x"`} {
		if _, _, err := decodePlan([]byte(plan + more)); err == nil {
			t.Errorf("accepted content after the plan: %s", more)
		}
	}
	for _, bad := range []string{"", "{", `{"Other":1}`} {
		if _, _, err := decodePlan([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestFixtureName(t *testing.T) {
	for name, want := range map[string]bool{
		"two.pdf": true, "a-b_c.1": true, ".ignore": true, ".hidden.txt": true,
		"": false, ".": false, "..": false, "..a": false, ".-a": false, "-a": false,
		"a/b": false, "./a": false, "../a": false, ".a/b": false, "a\n": false,
	} {
		if got := fixtureName.MatchString(name); got != want {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}
