package client

import (
	"os"
	"path/filepath"
	"testing"
)

// A hard link stands for the second spelling that a file system ignoring case accepts.
// The names differ by more than case, so that the test also runs on such a file system.
func TestClipSpelling(t *testing.T) {
	dir := t.TempDir()
	target := ResolvedTarget{Dir: dir, Base: "clip.mp4"}
	for _, name := range []string{"SHOW-1.MOV", "SHOW-2.MOV", "notes.txt", "clip-3.mp4"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(dir, "SHOW-1.MOV"), filepath.Join(dir, "clip-1.mp4")); err != nil {
		t.Fatal(err)
	}
	for entry, want := range map[string]string{
		"SHOW-1.MOV": "clip-1.mp4", "clip-3.mp4": "clip-3.mp4", "SHOW-2.MOV": "", "notes.txt": "",
	} {
		if got := clipSpelling(target, entry); got != want {
			t.Errorf("clipSpelling(%s) = %q, want %q", entry, got, want)
		}
	}
	paths, err := ExistingClipSequence(target)
	if err != nil || len(paths) != 2 {
		t.Errorf("clips = %q, %v, want each clip once", paths, err)
	}
}
