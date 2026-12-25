package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestLatePublication changes a path after every check, as another program can while the files before it are saved.
func TestLatePublication(t *testing.T) {
	for name, tc := range map[string]struct {
		old    string
		change func(path string) error
		want   string
	}{
		"free":     {"", func(string) error { return nil }, "photo"},
		"same":     {"old", func(string) error { return nil }, "photo"},
		"new file": {"", func(path string) error { return os.WriteFile(path, []byte("other"), 0o600) }, "other"},
		"other file": {"old", func(path string) error {
			return errors.Join(os.WriteFile(path+".new", []byte("other"), 0o600), os.Rename(path+".new", path))
		}, "other"},
	} {
		dir := t.TempDir()
		staged, input, path := filepath.Join(dir, "staged"), filepath.Join(dir, "in"), filepath.Join(dir, "out.png")
		if err := errors.Join(os.WriteFile(staged, []byte("photo"), 0o600), os.WriteFile(input, []byte("x"), 0o600)); err != nil {
			t.Fatal(err)
		}
		if tc.old != "" {
			if err := os.WriteFile(path, []byte(tc.old), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		r := Request{Input: input, Output: path, Force: true}
		before, err := r.neighbors()
		if err != nil {
			t.Fatal(err)
		}
		f := File{Path: path, staged: staged}
		if f.sum, err = sumOf(section([]byte("photo"))); err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(r.allow(&f, before), tc.change(path)); err != nil {
			t.Fatal(err)
		}
		var conflict *ConflictError
		err = mapOutput(path, f.publish(), true)
		if got, _ := os.ReadFile(path); string(got) != tc.want || errors.As(err, &conflict) != (tc.want == "other") || err != nil && conflict == nil {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}
