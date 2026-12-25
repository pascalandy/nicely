package main

import (
	"runtime"
	"strings"
	"testing"
)

// A file for the other system compiles for that system, which no other local check does.
func TestForeignFileCompiles(t *testing.T) {
	stubLint(t)
	root := sharedFixture(t)
	other := map[string]string{"linux": "darwin", "darwin": "linux"}[runtime.GOOS]
	put(t, root, "sdk/lone/lone_"+other+".go", "package lone\n\nconst System string = 1\n")
	// A red vet of this system never hides the other one.
	t.Setenv("NCLY_SHARED_VET", "7")
	if r := invoke(t, root, "--keep-going"); r.err == nil || !strings.Contains(r.stderr, "exit status 7") || !strings.Contains(r.stderr, "the files for "+other) || !strings.Contains(r.stderr, "cannot use 1") {
		t.Fatalf("a file that does not compile for %s passed: %+v", other, r)
	}
}

// A deleted file for the other system can break its package there, and a changed one its importers.
func TestForeignFileReachesItsImporters(t *testing.T) {
	stubLint(t)
	other := map[string]string{"linux": "darwin", "darwin": "linux"}[runtime.GOOS]
	root := sharedFixture(t)
	put(t, root, "providers/leaf/system.go", "package leaf\n\nimport \"example.com/check-fixture/sdk/lone\"\n\nvar System = lone.System\n")
	testGit(t, root, "add", ".")
	testGit(t, root, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Fixture", "-c", "user.email=test@example.com", "commit", "-qm", "importer")
	testGit(t, root, "tag", "-f", "base")
	for name, breakIt := range map[string]func(){
		"renamed symbol": func() { put(t, root, "sdk/lone/lone_"+other+".go", "package lone\n\nconst Renamed = 1\n") },
		"deleted file":   func() { testGit(t, root, "rm", "-q", "sdk/lone/lone_"+other+".go") },
	} {
		breakIt()
		if r := invoke(t, root, "--phase", "code", "--keep-going"); r.err == nil || !strings.Contains(r.stderr, "undefined: lone.System") {
			t.Errorf("%s: the importer still passed for %s: %+v", name, other, r)
		}
		testGit(t, root, "reset", "-q", "--hard")
	}
}
