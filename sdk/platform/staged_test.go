package platform

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestPublishStaged(t *testing.T) {
	for _, change := range []string{"create", "replace", "late", "removed", "edit", "substitute", "symlink"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			f := StagedFile{Stage: dir + "/stage", Path: dir + "/out"}
			write := func(path, data string) {
				if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(f.Stage, "result")
			if change != "create" && change != "late" {
				write(f.Path, "old")
				f.Before = status(t, f.Path)
			}
			want, code := "result", error(nil)
			switch change {
			case "late":
				write(f.Path, "new")
				want, code = "new", fs.ErrExist
			case "edit":
				waitTick(t, f.Path)
				write(f.Path, "new")
				if err := os.Chtimes(f.Path, f.Before.ModTime(), f.Before.ModTime()); err != nil {
					t.Fatal(err)
				}
				want, code = "new", ErrOutputChanged
			case "removed", "substitute":
				if err := os.Remove(f.Path); err != nil {
					t.Fatal(err)
				}
				want, code = "", ErrOutputChanged
				if change == "substitute" {
					write(f.Path, "replacement")
					want = "replacement"
				}
			case "symlink":
				if err := os.Remove(f.Stage); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(f.Path, f.Stage); err != nil {
					t.Fatal(err)
				}
				want, code = "old", fs.ErrInvalid
			}
			if err := PublishStaged(t.Context(), f); !errors.Is(err, code) {
				t.Fatalf("got %v, want %v", err, code)
			}
			b, err := os.ReadFile(f.Path)
			if string(b) != want || want == "" && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("destination %q, %v", b, err)
			}
		})
	}
}

func TestPublishStagedSet(t *testing.T) {
	for _, conflict := range []bool{true, false} {
		dir := t.TempDir()
		one := StagedFile{Stage: dir + "/stage", Path: dir + "/dest"}
		two := StagedFile{Stage: dir + "/next", Path: dir + "/other"}
		for path, text := range map[string]string{one.Stage: "result", one.Path: "original", two.Stage: "more"} {
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		one.Before = status(t, one.Path)
		if conflict {
			two.Path = dir + "/missing/other"
		}
		err := PublishStaged(t.Context(), one, two)
		got, readErr := os.ReadFile(one.Path)
		if readErr != nil || conflict && (err == nil || string(got) != "original") || !conflict && (err != nil || string(got) != "result") {
			t.Fatalf("conflict=%t: %v %q %v", conflict, err, got, readErr)
		}
	}
}
