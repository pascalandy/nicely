package platform

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestAfterReplace(t *testing.T) {
	for name, tc := range map[string]struct {
		linked bool
		edit   func(t *testing.T, path string)
		same   bool
	}{
		"other name of the replaced file": {linked: true, same: true},
		"other file":                      {same: true},
		"other file, edited":              {edit: func(t *testing.T, p string) { rewrite(t, p, "new", 0) }},
		"other name, edited in size":      {linked: true, edit: func(t *testing.T, p string) { rewrite(t, p, "more", os.O_APPEND) }},
		"other name, edited, size kept":   {linked: true, edit: func(t *testing.T, p string) { rewrite(t, p, "new", 0) }},
		"other name, with other mode":     {linked: true, edit: func(t *testing.T, p string) { must(t, os.Chmod(p, 0o640)) }},
		"other name, replaced": {linked: true, edit: func(t *testing.T, p string) {
			must(t, os.WriteFile(p+"x", []byte("old"), 0o600))
			must(t, os.Rename(p+"x", p))
		}},
		"other name, removed": {linked: true, edit: func(t *testing.T, p string) { must(t, os.Remove(p)) }},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
			must(t, os.WriteFile(first, []byte("old"), 0o600))
			if tc.linked {
				must(t, os.Link(first, second))
			} else {
				must(t, os.WriteFile(second, []byte("old"), 0o600))
			}
			replaced, was := info(t, first), info(t, second)
			waitTick(t, second)
			must(t, os.WriteFile(first+".new", []byte("done"), 0o600))
			must(t, os.Rename(first+".new", first))
			if tc.edit != nil {
				tc.edit(t, second)
			}
			expected := AfterReplace(second, was, replaced)
			now, err := os.Stat(second)
			if same := err == nil && Unchanged(expected, now); same != tc.same {
				t.Errorf("unchanged=%t, want %t", same, tc.same)
			}
			if tc.linked && tc.same && Unchanged(was, now) {
				t.Error("the replacement did not change the other name, so this case proves nothing")
			}
		})
	}
	if AfterReplace("absent", nil, nil) != nil {
		t.Error("a new destination gained file information")
	}
}

func info(t *testing.T, path string) fs.FileInfo {
	t.Helper()
	i, err := os.Lstat(path)
	must(t, err)
	return i
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
