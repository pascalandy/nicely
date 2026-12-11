package client

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestResolveOutputTargetAndSymlinkParentAliases(t *testing.T) {
	root := t.TempDir()
	realInner := filepath.Join(root, "real", "inner")
	if err := os.MkdirAll(realInner, 0o700); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(root, "real", "victim.mp4")
	if err := os.WriteFile(victim, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirLink := filepath.Join(root, "dir-link")
	if err := os.Symlink(realInner, dirLink); err != nil {
		t.Fatal(err)
	}

	aliasPath := dirLink + "/../victim.mp4"
	target, err := ResolveOutputTarget(aliasPath, "output")
	if err != nil {
		t.Fatalf("ResolveOutputTarget failed: %v", err)
	}
	if exists, err := OutputExists(target, "output"); err != nil || !exists {
		t.Fatalf("OutputExists = %v, %v; want true", exists, err)
	}
	assertCode(t, ValidateDistinctPaths(victim, aliasPath, "output"), string(contract.UsageInvalid))

	// Dangling symlink through a directory symlink resolves into real/, not root/.
	dangling := filepath.Join(root, "dangling.mp4")
	if err := os.Symlink("dir-link/../new-out.mp4", dangling); err != nil {
		t.Fatal(err)
	}
	dTarget, err := ResolveOutputTarget(dangling, "output")
	if err != nil {
		t.Fatalf("ResolveOutputTarget dangling failed: %v", err)
	}
	wantDir, err := filepath.EvalSymlinks(filepath.Join(root, "real"))
	if err != nil {
		t.Fatal(err)
	}
	if dTarget.Dir != wantDir || dTarget.Base != "new-out.mp4" {
		t.Fatalf("dangling resolved to dir=%q base=%q, want dir=%q base=new-out.mp4", dTarget.Dir, dTarget.Base, wantDir)
	}
	if exists, err := OutputExists(dTarget, "output"); err != nil || !exists {
		t.Fatalf("dangling symlink OutputExists = %v, %v; want true", exists, err)
	}
}

func TestResolveOutputTargetRejectsLoopsAndInvalidTargets(t *testing.T) {
	root := t.TempDir()
	usage := string(contract.UsageInvalid)
	loopA := filepath.Join(root, "loopA")
	loopB := filepath.Join(root, "loopB")
	if err := os.Symlink("loopB", loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loopA", loopB); err != nil {
		t.Fatal(err)
	}
	_, err := ResolveOutputTarget(loopA, "output")
	assertCode(t, err, usage)
	_, err = ResolveOutputTarget("-", "output")
	assertCode(t, err, usage)
	_, err = ResolveOutputTarget(root, "output")
	assertCode(t, err, usage)
	_, err = ResolveOutputTarget(filepath.Join(root, "missing", "out.mp4"), "output")
	assertCode(t, err, usage)

	if os.Geteuid() != 0 {
		roDir := filepath.Join(root, "readonly")
		if err := os.Mkdir(roDir, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(roDir, 0o700) })
		_, err = ResolveOutputTarget(filepath.Join(roDir, "out.mp4"), "output")
		assertCode(t, err, usage)
	}
}

func TestClipSequenceAndSidecarAliasGuards(t *testing.T) {
	root := t.TempDir()
	usage := string(contract.UsageInvalid)
	realDir := filepath.Join(root, "real")
	if err := os.MkdirAll(filepath.Join(realDir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(realDir, "in.mp4")
	inSRT := filepath.Join(realDir, "in.srt")
	if err := os.WriteFile(input, []byte("v"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inSRT, []byte("1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(input, filepath.Join(realDir, "seq-0.mp4")); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Join(realDir, "sub"), link); err != nil {
		t.Fatal(err)
	}
	target, err := ResolveOutputTarget(link+"/../seq.mp4", "output")
	if err != nil {
		t.Fatal(err)
	}
	assertCode(t, ValidateClipSequenceGuards(input, target, []string{".srt"}), usage)

	// Sidecar collision against input sidecar is rejected too.
	outTarget, err := ResolveOutputTarget(link+"/../in.mkv", "output")
	if err != nil {
		t.Fatal(err)
	}
	assertCode(t, ValidateSidecarGuards([]string{input}, outTarget, []string{".srt"}), usage)
}

func TestSafeFileArg(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/abs/-clip.mp4", "/abs/-clip.mp4"},
		{"./-clip.mp4", "./-clip.mp4"},
		{"../-clip.mp4", "../-clip.mp4"},
		{"-clip.mp4", "./-clip.mp4"},
		{":mic", "./:mic"},
		{"normal.mp4", "normal.mp4"},
	} {
		if got := safeFileArg(tc.in); got != tc.want {
			t.Errorf("safeFileArg(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
