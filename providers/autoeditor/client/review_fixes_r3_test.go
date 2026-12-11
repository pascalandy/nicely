package client

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestClipSequenceNumericOrdering(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "part.mp4")
	for i := range 12 {
		name := filepath.Join(dir, fmt.Sprintf("part-%d.mp4", i))
		if err := os.WriteFile(name, []byte("clip"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	target, err := ResolveOutputTarget(outPath, "output")
	if err != nil {
		t.Fatal(err)
	}
	got, err := ExistingClipSequence(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 12 {
		t.Fatalf("len(ExistingClipSequence) = %d, want 12", len(got))
	}
	for i, path := range got {
		want := filepath.Join(target.Dir, fmt.Sprintf("part-%d.mp4", i))
		if path != want {
			t.Fatalf("ExistingClipSequence[%d] = %q, want %q", i, path, want)
		}
	}

	names := []string{"part-10.mp4", "part-2.mp4", "part-11.mp4", "part-0.mp4", "part-1.mp4", "part-9.mp4"}
	sortClipSequenceNames("part.mp4", names)
	wantOrder := []string{"part-0.mp4", "part-1.mp4", "part-2.mp4", "part-9.mp4", "part-10.mp4", "part-11.mp4"}
	for i := range wantOrder {
		if names[i] != wantOrder[i] {
			t.Fatalf("sortClipSequenceNames[%d] = %q, want %q (all=%v)", i, names[i], wantOrder[i], names)
		}
	}
}
