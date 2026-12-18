package testutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// owned builds a workspace as an attempt has it: the marker names the folder, with a tmp and a home folder.
// top bounds each search of a test, so a marker above the test itself changes no expectation.
func owned(t *testing.T) (top, root, temp, home string) {
	t.Helper()
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root = filepath.Join(top, "owned")
	temp, home = filepath.Join(root, "tmp"), filepath.Join(root, "home")
	for _, dir := range []string{filepath.Join(temp, "case"), home, filepath.Join(top, "plain")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	mark(t, root, root, "owned")
	return top, root, temp, home
}

func mark(t *testing.T, folder, dir, id string) {
	t.Helper()
	b, err := json.Marshal(map[string]string{"Dir": dir, "ID": id})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, ".owner.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestPlace(t *testing.T) {
	top, root, temp, home := owned(t)
	inside, plain := filepath.Join(temp, "case"), filepath.Join(top, "plain")
	check := func(name, dir, home, wantOwner string, wantAttempt bool) {
		t.Helper()
		owner, attempt, err := place(dir, home, top)
		if err != nil || owner != wantOwner || attempt != wantAttempt {
			t.Errorf("%s: owner %q, attempt %v, error %v, want %q and %v", name, owner, attempt, err, wantOwner, wantAttempt)
		}
	}
	check("no marker up to the top", plain, home, "", false)
	check("the scratch environment of the workspace", inside, home, root, true)
	// Each of these is a marker without the scratch environment of its workspace: a leftover.
	check("home outside the workspace", inside, plain, root, false)
	check("home is the workspace, not its home folder", inside, root, root, false)
	check("no home", inside, "", root, false)
	check("home is absent", inside, filepath.Join(top, "absent"), root, false)
	check("folder below the workspace, outside its tmp", home, home, root, false)
	nested := filepath.Join(temp, "nested")
	if err := os.MkdirAll(filepath.Join(nested, "tmp", "case"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, ".owner.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	check("nearer marker that names no workspace", filepath.Join(nested, "tmp", "case"), home, nested, false)
	mark(t, root, plain, "owned")
	check("marker that names another folder", inside, home, root, false)
}

func TestTempDirOutsideAnAttempt(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The run itself may sit below an owned folder, where the helper cannot return a folder.
	// This search is written apart from the helper, so a fault of the helper cannot hide here.
	for above := root; above != filepath.Dir(above); above = filepath.Dir(above) {
		if _, err := os.Lstat(filepath.Join(above, ".owner.json")); err == nil {
			t.Skipf("this test itself runs below the owned folder %s", above)
		}
	}
	// Go creates test folders below GOTMPDIR when it is set, and below TMPDIR otherwise.
	t.Setenv("GOTMPDIR", root)
	t.Setenv("TMPDIR", root)
	var dir string
	t.Run("workspace", func(t *testing.T) { dir = TempDir(t) })
	if rel, err := filepath.Rel(root, dir); err != nil || rel == "." || !filepath.IsLocal(rel) {
		t.Fatalf("test folder %q is not below the temporary folder %q", dir, root)
	}
}

func TestTempDirSkipsInsideAnAttempt(t *testing.T) {
	top, _, temp, home := owned(t)
	t.Setenv("GOTMPDIR", temp)
	t.Setenv("TMPDIR", temp)
	returned, skipped := false, false
	t.Run("workspace", func(t *testing.T) {
		defer func() { skipped = t.Skipped() }()
		tempDir(t, home)
		returned = true
	})
	if returned || !skipped {
		t.Fatalf("a test inside an attempt ran: returned %v, skipped %v", returned, skipped)
	}
	// Nothing was written beside the workspace: the fixture made `owned` and `plain`.
	entries, err := os.ReadDir(top)
	if err != nil || len(entries) != 2 {
		t.Fatalf("the parent of the workspace holds %d entries: %v", len(entries), err)
	}
}
