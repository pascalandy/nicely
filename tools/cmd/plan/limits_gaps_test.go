package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLimitsRefuseNewFileGaps(t *testing.T) {
	const gapFile = "tools/cmd/plan/file_gaps_inputs_test.go"
	gaps := func(verbs string) string {
		return "package main\n\nvar missingInputs = map[string]string{\n\t\"demo\": \"" + verbs + "\",\n}\n"
	}
	manifest := "[[commands]]\npath = \"demo old\"\n\n[[commands]]\npath = \"demo found\"\n\n[[commands]]\npath = \"demo tested\"\n"
	for _, tc := range []struct{ name, verbs, problem string }{
		{"unchanged", "old", ""},
		{"old gap found by a better check", "old, found", ""},
		{"new command", "old, fresh", `"demo fresh" is a new command`},
		{"removed case", "old, tested", `"demo tested" had a damage case`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := limitsRepository(t, map[string]string{
				gapFile:                               gaps("old"),
				"providers/demo/manifest.toml":        manifest,
				"providers/demo/damage_guard_test.go": "package demo\n\nimport \"github.com/pascalandy/nicely/sdk/providertest\"\n\nfunc TestDamageGuard(t *testing.T) {\n\tprovidertest.DamagedFile(t, Provider, `demo tested`, whole, setup)\n}\n",
			})
			write(t, filepath.Join(root, gapFile), gaps(tc.verbs))
			limitsTestGit(t, root, "add", gapFile)
			var want []string
			if tc.problem != "" {
				want = []string{tc.problem}
			}
			assertLimits(t, root, want)
			assertLimits(t, root, want, "--base", "HEAD")
		})
	}
}

// A base that Git cannot read must fail, since an unread guard looks like a missing one.
func TestLimitsStopOnUnreadableBase(t *testing.T) {
	const guard = "providers/demo/damage_guard_test.go"
	root := limitsRepository(t, map[string]string{guard: "package demo\n", "providers/demo/manifest.toml": "[[commands]]\npath = \"demo run\"\n"})
	id, err := limitsGit(root, "rev-parse", "HEAD:"+guard)
	if err != nil {
		t.Fatal(err)
	}
	hash := strings.TrimSpace(string(id))
	if err := os.Remove(filepath.Join(root, ".git/objects", hash[:2], hash[2:])); err != nil {
		t.Fatal(err)
	}
	changes := []change{{path: "tools/cmd/plan/file_gaps_inputs_test.go", new: []byte("package main\n\nvar missingInputs = map[string]string{\"demo\": \"run\"}\n")}}
	if _, err := gapProblems(root, "HEAD", changes); err == nil {
		t.Fatal("expected the Git failure")
	}
}
