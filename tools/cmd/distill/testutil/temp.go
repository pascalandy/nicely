// Package testutil supplies the base folder of the simulated workspaces of distillation tests.
package testutil

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// home is read before any test changes the environment.
var home = os.Getenv("HOME")

// TempDir returns a test folder that can hold a simulated workspace.
// An attempt runs in the scratch environment of its workspace, and no workspace may sit below an owned folder.
// A test that needs one cannot run there and cannot write elsewhere, so it is skipped with that reason.
// Below any other owned folder the marker is a leftover, and the test fails.
func TempDir(t *testing.T) string {
	t.Helper()
	return tempDir(t, home)
}

func tempDir(t *testing.T, home string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	owner, attempt, err := place(dir, home, "")
	if err != nil {
		t.Fatal(err)
	}
	if owner == "" {
		return dir
	}
	if !attempt {
		t.Fatalf("the temporary folder is below the owned folder %s, which is not the workspace of a running attempt: remove that marker or move the temporary folder", owner)
	}
	t.Skipf("the temporary folder is inside the workspace of an attempt, %s: run this test outside it", owner)
	return ""
}

// place names the nearest owned folder from dir up to top, or up to the root when top is empty.
// It reports an attempt when that folder holds the scratch environment of the process.
// Then its marker names the folder, dir sits below its tmp folder, and home is its home folder.
func place(dir, home, top string) (owner string, attempt bool, err error) {
	owner, err = ownedParent(dir, top)
	if err != nil || owner == "" {
		return owner, false, err
	}
	var saved struct{ Dir, ID string }
	b, err := os.ReadFile(filepath.Join(owner, ".owner.json"))
	if err != nil || json.Unmarshal(b, &saved) != nil || saved.Dir != owner || saved.ID != filepath.Base(owner) {
		return owner, false, nil
	}
	if !strings.HasPrefix(dir, filepath.Join(owner, "tmp")+string(filepath.Separator)) || home == "" {
		return owner, false, nil
	}
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		return owner, false, nil
	}
	return owner, resolved == filepath.Join(owner, "home"), nil
}

// ownedParent names the nearest folder, from dir up to top, that carries the marker of a workspace.
// It reads the marker as workspace.Create does: anything but an absent marker counts.
func ownedParent(dir, top string) (string, error) {
	for current := dir; ; current = filepath.Dir(current) {
		_, err := os.Lstat(filepath.Join(current, ".owner.json"))
		if err == nil {
			return current, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if current == top || current == filepath.Dir(current) {
			return "", nil
		}
	}
}
