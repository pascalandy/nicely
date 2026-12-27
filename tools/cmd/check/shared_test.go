package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// sharedFixture adds a scripts/test.sh that names the race packages, a package of the SDK that no other
// one imports, and embedded files.
func sharedFixture(t *testing.T) string {
	t.Helper()
	root := fixture(t)
	for name, data := range map[string]string{
		"sdk/lone/lone.go":           "package lone\nimport _ \"embed\"\n//go:embed words.toml\nvar Words string\n",
		"sdk/lone/lone_test.go":      "package lone\nimport \"testing\"\nfunc TestLone(t *testing.T) {}\n",
		"sdk/lone/words.toml":        "word = 1\n",
		"sdk/lone/loose.toml":        "word = 1\n",
		"sdk/lone/lone_darwin.go":    "package lone\nconst System = 1\n",
		"sdk/lone/lone_linux.go":     "package lone\nconst System = 1\n",
		"sdk/lone/never_darwin.go":   "//go:build never\n\npackage lone\n",
		"sdk/lone/never_linux.go":    "//go:build never\n\npackage lone\n",
		"sdk/lone/other_windows.go":  "package lone\n",
		"providers/leaf/uses.go":     "package leaf\nimport \"example.com/check-fixture/sdk/lone\"\nvar Words = lone.Words\n",
		"justfile":                   "limits *args:\n    @true\ntest-shell:\n    @echo script tests ran; exit 7\ntemplate *group:\n    @echo template test ran; exit 7\n",
		".gitleaks.toml":             "[[rules]]\nid = 'check-probe'\nregex = 'CHECKER_SECRET_SENTINEL_[0-9]+'\n",
		"scripts/test.sh":            "[[ \"$*\" == 'packages race' ]] && go list ./sdk/... ./internal/...\n",
		".agents/skills/a/review.md": "text\n",
	} {
		put(t, root, name, data)
	}
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "shared")
	testGit(t, root, "tag", "-f", "base")
	return root
}

func racedDirs(p plan) []string {
	var dirs []string
	for _, target := range p.Targets {
		if target.Race {
			dirs = append(dirs, target.Dir)
		}
	}
	slices.Sort(dirs)
	return dirs
}

// Shared code selects the race detector for what it reaches, and the template test for what a
// rendered provider builds. A file for the other system selects a vet for that system.
func TestSharedCodeSelectsRaceAndTemplate(t *testing.T) {
	root := sharedFixture(t)
	other := map[string]string{"linux": "darwin", "darwin": "linux"}[runtime.GOOS]
	for _, tc := range []struct {
		name, data string
		tier       string
		race       []string
		shared     bool
		foreign    bool
	}{
		{"sdk/lone/lone.go", "package lone\nimport _ \"embed\"\n//go:embed words.toml\nvar Words string\nvar More = 1\n", "affected", []string{"sdk/lone"}, true, false},
		{"sdk/lone/lone_test.go", "package lone\n", "affected", []string{"sdk/lone"}, false, false},
		{"internal/cli/cli.go", "package cli\nconst Value = 2\n", "affected", []string{"internal/cli"}, true, false},
		{"providers/leaf/leaf.go", "package leaf\nconst Value = 2\n", "affected", nil, false, false},
		{"sdk/lone/words.toml", "word = 2\n", "affected", []string{"sdk/lone"}, true, false},
		{"sdk/lone/loose.toml", "word = 2\n", "full", nil, false, false},
		{"sdk/lone/lone_" + other + ".go", "package lone\nconst System = 2\n", "affected", []string{"sdk/lone"}, false, true},
		{"sdk/lone/never_" + other + ".go", "//go:build never\n\npackage lone\nvar A = 1\n", "full", nil, false, false},
		{"sdk/lone/other_windows.go", "package lone\nvar A = 1\n", "full", nil, false, false},
		{"providers/skill/nicely-providers/SKILL.md", "text\n", "affected", []string{}, true, false},
		{"providers/skill/skill.go", "package skill\nconst Value = 2\n", "affected", nil, true, false},
		{"providers/skill/locales/en.toml", "a = 1\n", "affected", nil, true, false},
		{"providers/skill/nicely/SKILL.md", "text\n", "affected", nil, false, false},
		{".agents/skills/a/review.md", "changed\n", "affected", nil, false, false},
		{"docs/qa/record.json", "{}\n", "affected", nil, false, false},
		{"docs/other.json", "{}\n", "full", nil, false, false},
		{".agents/skills/a/scripts/run.sh", "true\n", "full", nil, false, false},
	} {
		put(t, root, tc.name, tc.data)
		p := planned(t, root)
		if p.Tier != tc.tier || !slices.Equal(racedDirs(p), tc.race) || p.Shared != tc.shared || slices.Equal(p.Foreign[other], []string{"example.com/check-fixture/providers/leaf", "example.com/check-fixture/sdk/lone"}) != tc.foreign {
			t.Errorf("%s: tier %s, race %v, shared %t, foreign %v, want %+v", tc.name, p.Tier, racedDirs(p), p.Shared, p.Foreign, tc)
		}
		if strings.HasPrefix(tc.name, ".agents/") && p.Tier == "affected" && (!hasTarget(p, "providers/skill") || !hasTarget(p, "tools/cmd/plan")) {
			t.Errorf("%s skipped a reader: %+v", tc.name, p.Targets)
		}
		testGit(t, root, "clean", "-fdq")
		testGit(t, root, "checkout", "-q", ".")
	}
}

// stubLint replaces the linters of a whole check, which the fixture has no module for. Other calls run the real go.
func stubLint(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("gitleaks"); err != nil {
		t.Skip("gitleaks is required for a whole check")
	}
	real, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	put(t, bin, "go", `#!/usr/bin/env bash
case "$*" in
"tool -n nicelyvet") echo /fixture/nicelyvet; exit 0 ;;
tool*golangci-lint*) exit 0 ;;
"vet -vettool="*) exit "${NCLY_SHARED_VET:-0}" ;;
esac
exec "${NCLY_SHARED_GO}" "$@"
`)
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NCLY_SHARED_GO", real)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// The whole check races the marked package and runs the template test last. The hooks run neither.
func TestWholeCheckRacesAndRunsTheTemplate(t *testing.T) {
	stubLint(t)
	root := sharedFixture(t)
	// The two writers race, and the test still passes without the detector.
	put(t, root, "sdk/lone/lone_test.go", `package lone
import ("sync"; "testing")
func TestLone(t *testing.T) {
	var wg sync.WaitGroup
	n := 0
	for range 2 { wg.Go(func() { for range 1000 { n++ } }) }
	wg.Wait()
	_ = n
}
`)
	if r := invoke(t, root, "--phase", "test"); r.err != nil {
		t.Fatalf("the hook ran the race detector: %+v", r)
	}
	if r := invoke(t, root, "--keep-going"); r.err == nil || !strings.Contains(r.out, "WARNING: DATA RACE") || strings.Contains(r.out, "template test ran") {
		t.Fatalf("the planted race passed, or a test file started the template test: %+v", r)
	}
	testGit(t, root, "checkout", "-q", ".")
	put(t, root, "sdk/lone/lone.go", "package lone\n\nimport _ \"embed\"\n\n//go:embed words.toml\nvar Words string\n\nvar More = 1\n")
	for _, args := range [][]string{{"--keep-going"}, {"--keep-going", "--jobs", "3"}} {
		r := invoke(t, root, args...)
		checkTierCoverage(t, r.stderr)
		if r.err == nil || !strings.Contains(r.out, "script tests ran") || !strings.Contains(r.out, "template test ran") || strings.Count(r.stderr, "exit=7")+strings.Count(r.stderr, "exit status 7") < 2 {
			t.Fatalf("%v: the red template test did not fail the check: %+v", args, r)
		}
	}
	if r := invoke(t, root, "--phase", "test"); r.err != nil || strings.Contains(r.out, "template test ran") {
		t.Fatalf("the hook ran the template test: %+v", r)
	}
}

// On GitHub, shared code takes the parts of the full tier, which run at the same time. A file for the
// other system alone does not, and the full tier vets that system too.
func TestSharedCodeAsksGitHubForEveryPart(t *testing.T) {
	root := sharedFixture(t)
	foreign := "sdk/lone/lone_" + map[string]string{"linux": "darwin", "darwin": "linux"}[runtime.GOOS] + ".go"
	for want, names := range map[string][]string{
		"full=true\n":                  {"sdk/lone/lone.go", foreign},
		"full=false\nintegration=":     {"sdk/lone/lone_test.go"},
		"full=false\nintegration=true": {foreign},
	} {
		for _, name := range names {
			put(t, root, name, "package lone\n\nconst System = 2\n")
		}
		if names[0] == "sdk/lone/lone.go" {
			put(t, root, names[0], "package lone\n\nvar Words string\n")
		}
		out := filepath.Join(t.TempDir(), "output")
		put(t, filepath.Dir(out), "output", "")
		if p := planned(t, root, "--github-output", out); p.Tier != "affected" {
			t.Fatalf("%v: the plan itself must stay affected: %+v", names, p)
		}
		if data, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(data), want) {
			t.Errorf("%v: GitHub got %q, %v, want %q", names, data, err, want)
		}
		testGit(t, root, "checkout", "-q", ".")
	}
}

// A deleted embedded file has no owner left, so the full tier decides.
func TestDeletedEmbeddedFileSelectsFull(t *testing.T) {
	root := sharedFixture(t)
	testGit(t, root, "rm", "-q", "sdk/lone/words.toml")
	put(t, root, "sdk/lone/lone.go", "package lone\n\nvar Words string\n")
	if p := planned(t, root); p.Tier != "full" {
		t.Fatalf("a deleted shared file stayed affected: %+v", p)
	}
}

// Without a true list of the race packages, a plan would drop the detector in silence.
func TestWrongRaceListFails(t *testing.T) {
	for script, want := range map[string]string{
		"exit 0\n":                "names no package for the race detector",
		"echo ./sdk/lone\n":       "names an unknown package",
		"echo old.com/sdk/lone\n": "names an unknown package",
		"exit 3\n":                "exit status 3",
	} {
		root := sharedFixture(t)
		put(t, root, "scripts/test.sh", script)
		testGit(t, root, "add", ".")
		testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "wrong list")
		testGit(t, root, "tag", "-f", "base")
		put(t, root, "sdk/lone/lone_test.go", "package lone\n")
		if r := invoke(t, root, "--plan"); r.err == nil || !strings.Contains(r.stderr, want) {
			t.Errorf("%q: a plan with a wrong race list passed: %+v", script, r)
		}
	}
}
