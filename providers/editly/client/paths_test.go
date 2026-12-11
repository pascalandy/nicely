package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestResolveOutputTargetAndSymlinkSafety(t *testing.T) {
	dir := t.TempDir()
	realInner := filepath.Join(dir, "real", "inner")
	if err := os.MkdirAll(realInner, 0o700); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(dir, "dir-link")
	if err := os.Symlink(filepath.Join("real", "inner"), dirLink); err != nil {
		t.Fatal(err)
	}
	realIn := filepath.Join(dir, "real", "input.mp4")
	if err := os.WriteFile(realIn, []byte("video"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Directory symlink + .. must resolve to real/input.mp4, not dir/input.mp4.
	aliasOut := dirLink + "/../input.mp4"
	target, err := ResolveOutputTarget(aliasOut, "output")
	if err != nil {
		t.Fatalf("ResolveOutputTarget(%q): %v", aliasOut, err)
	}
	if !target.ResolvedExists || !target.RawExists {
		t.Fatalf("expected existing target for parent-symlink alias: %#v", target)
	}
	assertCode(t, ValidateDistinctPaths(realIn, target, "output"), string(contract.UsageInvalid))

	// Directory symlink + .. to a new file resolves inside real/.
	newAlias := dirLink + "/../fresh.mp4"
	freshTarget, err := ResolveOutputTarget(newAlias, "output")
	if err != nil {
		t.Fatalf("ResolveOutputTarget(%q): %v", newAlias, err)
	}
	wantReal, err := filepath.EvalSymlinks(filepath.Join(dir, "real"))
	if err != nil {
		t.Fatal(err)
	}
	if freshTarget.Resolved != wantReal+"/fresh.mp4" {
		t.Fatalf("resolved = %q, want %q", freshTarget.Resolved, wantReal+"/fresh.mp4")
	}

	// Chained relative dangling symlinks publish into the exact target directory.
	subDir := filepath.Join(dir, "sub")
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	hop2 := filepath.Join(subDir, "hop2.mp4")
	if err := os.Symlink("../real/final.mp4", hop2); err != nil {
		t.Fatal(err)
	}
	hop1 := filepath.Join(dir, "hop1.mp4")
	if err := os.Symlink("sub/hop2.mp4", hop1); err != nil {
		t.Fatal(err)
	}
	chainTarget, err := ResolveOutputTarget(hop1, "output")
	if err != nil {
		t.Fatalf("chained dangling symlink failed: %v", err)
	}
	if chainTarget.Resolved != wantReal+"/final.mp4" || !chainTarget.RawExists || chainTarget.ResolvedExists {
		t.Fatalf("unexpected chainTarget: %#v", chainTarget)
	}

	// Invalid targets must fail with USAGE_INVALID.
	loopLink := filepath.Join(dir, "loop.mp4")
	if err := os.Symlink("loop.mp4", loopLink); err != nil {
		t.Fatal(err)
	}
	missingParentLink := filepath.Join(dir, "dangling-missing.mp4")
	if err := os.Symlink("nope/out.mp4", missingParentLink); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"-",
		filepath.Join(dir, "noext"),
		filepath.Join(dir, "out.webm"),
		filepath.Join(dir, "playlist.m3u8"),
		filepath.Join(dir, "frames.txt"),
		filepath.Join(dir, "missing", "out.mp4"),
		dir,
		loopLink,
		missingParentLink,
	} {
		t.Run(filepath.Base(bad), func(t *testing.T) {
			_, err := ResolveOutputTarget(bad, "output")
			assertCode(t, err, string(contract.UsageInvalid))
		})
	}
}

func TestValidateComposeClipsAndTransitions(t *testing.T) {
	_, _, err := ValidateComposeClips([]string{"title:Line1\nLine2"}, false)
	assertCode(t, err, string(contract.UsageInvalid))

	_, _, err = ValidateComposeClips([]string{"https://example.com/A.PNG"}, true)
	assertCode(t, err, string(contract.UsageInvalid))

	_, remote, err := ValidateComposeClips([]string{"https://example.com/a.png"}, true)
	if err != nil || len(remote) != 1 {
		t.Fatalf("lowercase remote image failed: %v %v", remote, err)
	}

	for _, okName := range []string{"fade", "CrossWarp", "directional-left", "dummy", "random"} {
		if err := ValidateTransitionName(okName); err != nil {
			t.Fatalf("ValidateTransitionName(%q) failed: %v", okName, err)
		}
	}
	assertCode(t, ValidateTransitionName("not_a_real_transition"), CodeInvalidTransition)
	assertCode(t, ValidateTransitionName("Random"), CodeInvalidTransition)
	assertCode(t, ValidateTransitionName("DUMMY"), CodeInvalidTransition)
	assertCode(t, ValidateTransitionName("Directional-Left"), CodeInvalidTransition)
	assertCode(t, ValidateTransitionName("-fade"), string(contract.UsageInvalid))
}
