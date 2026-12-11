package client

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestOutputAndSidecarAliasGuards(t *testing.T) {
	t.Run("dangling sidecar symlink aliasing output", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "input.mp4")
		out := filepath.Join(dir, "out.mp4")
		if err := os.WriteFile(in, []byte("vid"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "input.srt"), []byte("1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("out.mp4", filepath.Join(dir, "out.srt")); err != nil {
			t.Fatal(err)
		}
		target, err := ResolveOutputTarget(out, "output")
		if err != nil {
			t.Fatal(err)
		}
		var usage *UsageError
		if err := ValidateSidecarGuards([]string{in}, target, []string{".srt"}); !errors.As(err, &usage) || usage.HintKey != "distinct_paths" {
			t.Fatalf("want UsageError(distinct_paths) for out.srt -> out.mp4, got %v", err)
		}
	})

	t.Run("hard-linked sidecar aliasing existing output", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "input.mp4")
		out := filepath.Join(dir, "out.mp4")
		for _, f := range []string{in, filepath.Join(dir, "input.srt"), out} {
			if err := os.WriteFile(f, []byte("data"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Link(out, filepath.Join(dir, "out.srt")); err != nil {
			t.Fatal(err)
		}
		target, err := ResolveOutputTarget(out, "output")
		if err != nil {
			t.Fatal(err)
		}
		var usage *UsageError
		if err := ValidateSidecarGuards([]string{in}, target, []string{".srt"}); !errors.As(err, &usage) || usage.HintKey != "distinct_paths" {
			t.Fatalf("want UsageError(distinct_paths) for hard-linked out.srt -> out.mp4, got %v", err)
		}
	})

	t.Run("two active sidecars aliasing each other", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "input.mp4")
		out := filepath.Join(dir, "out.mp4")
		for _, f := range []string{in, filepath.Join(dir, "input.srt"), filepath.Join(dir, "input.vtt")} {
			if err := os.WriteFile(f, []byte("data"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink("out.vtt", filepath.Join(dir, "out.srt")); err != nil {
			t.Fatal(err)
		}
		target, err := ResolveOutputTarget(out, "output")
		if err != nil {
			t.Fatal(err)
		}
		var usage *UsageError
		if err := ValidateSidecarGuards([]string{in}, target, []string{".srt", ".vtt"}); !errors.As(err, &usage) || usage.HintKey != "distinct_paths" {
			t.Fatalf("want UsageError(distinct_paths) for out.srt -> out.vtt, got %v", err)
		}
	})

	t.Run("clip sequence sidecar and numbered clip collisions", func(t *testing.T) {
		dir := t.TempDir()
		in := filepath.Join(dir, "input.mp4")
		out := filepath.Join(dir, "part.mp4")
		for _, f := range []string{in, filepath.Join(dir, "input.srt")} {
			if err := os.WriteFile(f, []byte("data"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink("part-0.mp4", filepath.Join(dir, "part.srt")); err != nil {
			t.Fatal(err)
		}
		target, err := ResolveOutputTarget(out, "output")
		if err != nil {
			t.Fatal(err)
		}
		var usage *UsageError
		if err := ValidateClipSequenceGuards(in, target, []string{".srt"}); !errors.As(err, &usage) || usage.HintKey != "distinct_paths" {
			t.Fatalf("want UsageError(distinct_paths) for dangling part.srt -> part-0.mp4, got %v", err)
		}

		if err := os.Remove(filepath.Join(dir, "part.srt")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("part-1.mp4", filepath.Join(dir, "part-0.mp4")); err != nil {
			t.Fatal(err)
		}
		if err := ValidateClipSequenceGuards(in, target, nil); !errors.As(err, &usage) || usage.HintKey != "distinct_paths" {
			t.Fatalf("want UsageError(distinct_paths) for part-0.mp4 -> part-1.mp4, got %v", err)
		}
	})
}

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
