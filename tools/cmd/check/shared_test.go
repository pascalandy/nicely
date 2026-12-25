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
		"justfile":                   "limits *args:\n    @true\ntemplate *group:\n    @echo template test ran; exit 7\n",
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
		template   bool
		foreign    bool
	}{
		{"sdk/lone/lone.go", "package lone\nimport _ \"embed\"\n//go:embed words.toml\nvar Words string\nvar More = 1\n", "affected", []string{"sdk/lone"}, true, false},
		{"sdk/lone/lone_test.go", "package lone\n", "affected", []string{"sdk/lone"}, false, false},
		{"internal/cli/cli.go", "package cli\nconst Value = 2\n", "affected", []string{"internal/cli"}, true, false},
		{"providers/leaf/leaf.go", "package leaf\nconst Value = 2\n", "affected", nil, false, false},
		{"sdk/lone/words.toml", "word = 2\n", "affected", []string{"sdk/lone"}, true, false},
		{"sdk/lone/loose.toml", "word = 2\n", "full", nil, false, false},
		{"sdk/lone/lone_" + other + ".go", "package lone\nconst System = 2\n", "affected", []string{"sdk/lone"}, true, true},
		{"sdk/lone/never_" + other + ".go", "//go:build never\n\npackage lone\nvar A = 1\n", "full", nil, false, false},
		{"sdk/lone/other_windows.go", "package lone\nvar A = 1\n", "full", nil, false, false},
		{"providers/skill/nicely-providers/SKILL.md", "text\n", "affected", []string{}, true, false},
		{"providers/skill/nicely/SKILL.md", "text\n", "affected", nil, false, false},
		{".agents/skills/a/review.md", "changed\n", "affected", nil, false, false},
		{"docs/qa/record.json", "{}\n", "affected", nil, false, false},
		{"docs/other.json", "{}\n", "full", nil, false, false},
		{".agents/skills/a/scripts/run.sh", "true\n", "full", nil, false, false},
	} {
		put(t, root, tc.name, tc.data)
		p := planned(t, root)
		if p.Tier != tc.tier || !slices.Equal(racedDirs(p), tc.race) || p.Template != tc.template || (len(p.Foreign[other]) == 1) != tc.foreign {
			t.Errorf("%s: tier %s, race %v, template %t, foreign %v, want %+v", tc.name, p.Tier, racedDirs(p), p.Template, p.Foreign, tc)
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
tool*golangci-lint* | "vet -vettool="*) exit 0 ;;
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
		if r.err == nil || !strings.Contains(r.out, "template test ran") || !strings.Contains(r.stderr, "phase=template") {
			t.Fatalf("%v: the red template test did not fail the check: %+v", args, r)
		}
	}
	if r := invoke(t, root, "--phase", "test"); r.err != nil || strings.Contains(r.out, "template test ran") {
		t.Fatalf("the hook ran the template test: %+v", r)
	}
}

// A file for the other system compiles for that system, which no other local check does.
func TestForeignFileCompiles(t *testing.T) {
	stubLint(t)
	root := sharedFixture(t)
	other := map[string]string{"linux": "darwin", "darwin": "linux"}[runtime.GOOS]
	put(t, root, "sdk/lone/lone_"+other+".go", "package lone\n\nconst System string = 1\n")
	if r := invoke(t, root, "--keep-going"); r.err == nil || !strings.Contains(r.stderr, "the files for "+other) || !strings.Contains(r.stderr, "cannot use 1") {
		t.Fatalf("a file that does not compile for %s passed: %+v", other, r)
	}
}

// A deleted embedded file has no owner left, so the full tier decides.
func TestDeletedEmbeddedFileSelectsFull(t *testing.T) {
	root := sharedFixture(t)
	testGit(t, root, "rm", "-q", "sdk/lone/loose.toml")
	if p := planned(t, root); p.Tier != "full" {
		t.Fatalf("a deleted shared file stayed affected: %+v", p)
	}
}

// Without the list of the race packages, a plan would drop the detector in silence.
func TestMissingRaceListFails(t *testing.T) {
	root := sharedFixture(t)
	put(t, root, "scripts/test.sh", "exit 0\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "no list")
	testGit(t, root, "tag", "-f", "base")
	put(t, root, "sdk/lone/lone_test.go", "package lone\n")
	if r := invoke(t, root, "--plan"); r.err == nil || !strings.Contains(r.stderr, "names no package for the race detector") {
		t.Fatalf("a plan without the race list passed: %+v", r)
	}
}
