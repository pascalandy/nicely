package editly

import (
	"bytes"
	"os"
	"runtime"
	"testing"
)

func TestLiveFailuresAndCodes(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)

	// Missing input clip and spec -> EDITLY_FILE_NOT_FOUND (exit 2).
	r.editlyFail(t, nil, "EDITLY_FILE_NOT_FOUND", 2, "compose", r.path("missing.mp4"), "--output", r.path("o1.mp4"))
	r.editlyFail(t, nil, "EDITLY_FILE_NOT_FOUND", 2, "render", r.path("missing.json5"))

	// Invalid JSON5 spec -> EDITLY_INVALID_SPEC (exit 2).
	badSpec := writeLiveFile(t, r.path("bad.json5"), `{ broken`)
	r.editlyFail(t, nil, "EDITLY_INVALID_SPEC", 2, "render", badSpec)
	canvasSpec := writeLiveFile(t, r.path("canvas.json5"), `{ clips: [{ duration: 1, layers: [{ type: 'canvas', func: 'x' }] }] }`)
	r.editlyFail(t, nil, "EDITLY_INVALID_SPEC", 2, "render", canvasSpec)

	// Corrupt clip -> EDITLY_INVALID_CLIP (exit 2).
	fakeMP4 := writeLiveFile(t, r.path("fake.mp4"), "not a video")
	r.editlyFail(t, nil, "EDITLY_INVALID_CLIP", 2, "compose", fakeMP4, "--output", r.path("o2.mp4"), "--fast")

	// Unknown transition shader -> EDITLY_INVALID_TRANSITION (exit 2).
	r.editlyFail(t, nil, "EDITLY_INVALID_TRANSITION", 2, "compose", "title:A", "title:B",
		"--output", r.path("o3.mp4"), "--transition-name", "not_a_real_transition", "--clip-duration", "1", "--fast")

	// Remote URL in spec without --allow-remote-requests -> EDITLY_REMOTE_REQUESTS_DENIED (exit 2).
	remoteSpec := writeLiveFile(t, r.path("remote.json5"), `{ clips: [{ duration: 1, layers: [{ type: 'image', path: 'https://example.com/a.png' }] }] }`)
	r.editlyFail(t, nil, "EDITLY_REMOTE_REQUESTS_DENIED", 2, "render", remoteSpec, "--output", r.path("o4.mp4"))

	// Unusable X display -> EDITLY_DISPLAY_UNAVAILABLE (exit 78) on Linux.
	if runtime.GOOS == "linux" {
		r.editlyFail(t, []string{"DISPLAY=:99"}, "EDITLY_DISPLAY_UNAVAILABLE", 78,
			"compose", "title:BadDisplay", "--output", r.path("o5.mp4"), "--clip-duration", "1", "--fast")
	}

	// Usage validation errors -> USAGE_INVALID (exit 2).
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", fx.image, "--output", r.path("noext"))
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", fx.image, "--output", r.path("o6.mp4"), "--width", "-10")
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", fx.image, "--output", r.path("o7.mp4"), "--transition-duration", "0")
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", badSpec, "--output", r.path("o8.mp4"))

	// Missing PATH and DISPLAY -> PREREQ_MISSING (exit 78) on doctor and call.
	emptyBin := t.TempDir()
	docOut, _, docExit := r.invoke(t, []string{"PATH=" + emptyBin, "DISPLAY="}, "doctor", "editly")
	if docExit != 78 {
		t.Fatalf("clean-PATH doctor exited %d, want 78: %s", docExit, docOut)
	}
	docEnv := decodeLive[liveEnvelope](t, docOut)
	if docEnv.OK || len(docEnv.Checks) < 3 {
		t.Fatalf("unexpected clean-PATH doctor checks: %#v", docEnv)
	}
	for _, c := range docEnv.Checks {
		if c.ID == "editly.display" && runtime.GOOS != "linux" {
			continue
		}
		if c.Code != "PREREQ_MISSING" || c.Hint == "" {
			t.Fatalf("expected PREREQ_MISSING with hint on clean PATH, got %#v", c)
		}
	}
	r.editlyFail(t, []string{"PATH=" + emptyBin, "DISPLAY="}, "PREREQ_MISSING", 78, "compose", "title:Clean", "--output", r.path("o9.mp4"))
}

func TestLiveHeadlessDisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux-only headless xvfb-run test")
	}
	r := newLiveRun(t)
	// DISPLAY="" triggers conditional xvfb-run wrapper cleanly.
	statusOut, errOut, exit := r.invoke(t, []string{"DISPLAY=", "WAYLAND_DISPLAY="}, "editly", "status")
	if exit != 0 {
		t.Fatalf("headless status exited %d: out=%s err=%s", exit, statusOut, errOut)
	}
	headlessOut := r.path("headless.mp4")
	got := r.editlyOK(t, []string{"DISPLAY=", "WAYLAND_DISPLAY="}, "compose", "title:Headless",
		"--output", headlessOut, "--clip-duration", "1", "--fast")
	if got.SizeBytes <= 0 || !r.probe(t, headlessOut).hasCodecType("video") {
		t.Fatalf("headless render failed: %#v", got)
	}
}

func TestLivePathSafetyAndSymlinks(t *testing.T) {
	r := newLiveRun(t)
	fx := r.makeFixtures(t)

	// Overwrite confirmation, permission preservation, and atomic rollback on failure.
	existing := writeLiveFile(t, r.path("keep.mp4"), "original-bytes")
	if err := os.Chmod(existing, 0o640); err != nil {
		t.Fatal(err)
	}
	r.editlyFail(t, nil, "CONFIRMATION_REQUIRED", 2, "compose", "title:NoForce", "--output", existing, "--clip-duration", "1", "--fast")
	if got, _ := os.ReadFile(existing); !bytes.Equal(got, []byte("original-bytes")) {
		t.Fatalf("refused overwrite modified file")
	}
	// Failed render with --force must never corrupt the existing target.
	fakeMP4 := writeLiveFile(t, r.path("bad-clip.mp4"), "corrupt")
	r.editlyFail(t, nil, "EDITLY_INVALID_CLIP", 2, "compose", fakeMP4, "--output", existing, "--force", "--fast")
	if got, _ := os.ReadFile(existing); !bytes.Equal(got, []byte("original-bytes")) {
		t.Fatalf("failed render corrupted existing target file")
	}
	// Successful --force overwrite preserves 0o640 permissions.
	r.editlyOK(t, nil, "compose", "title:Forced", "--output", existing, "--force", "--clip-duration", "1", "--fast")
	if st, err := os.Stat(existing); err != nil || st.Mode().Perm() != 0o640 {
		t.Fatalf("permissions changed after overwrite: %v %v", st.Mode().Perm(), err)
	}

	// Directory-symlink + .. alias cannot overwrite an input or bypass confirmation.
	realInner := r.path("real/inner")
	if err := os.MkdirAll(realInner, 0o700); err != nil {
		t.Fatal(err)
	}
	dirLink := r.path("dlink")
	if err := os.Symlink("real/inner", dirLink); err != nil {
		t.Fatal(err)
	}
	realImg := r.path("real/in.png")
	rawImg, _ := os.ReadFile(fx.image)
	if err := os.WriteFile(realImg, rawImg, 0o600); err != nil {
		t.Fatal(err)
	}
	r.editlyFail(t, nil, "USAGE_INVALID", 2, "compose", realImg, "--output", dirLink+"/../in.png", "--force")
	realExisting := writeLiveFile(t, r.path("real/exist.mp4"), "stay")
	r.editlyFail(t, nil, "CONFIRMATION_REQUIRED", 2, "compose", "title:Alias", "--output", dirLink+"/../exist.mp4", "--fast")
	if got, _ := os.ReadFile(realExisting); !bytes.Equal(got, []byte("stay")) {
		t.Fatalf("parent-symlink alias bypassed confirmation")
	}

	// Dangling relative symlink requires --force and publishes to its exact target directory.
	linkOut := r.path("dangling.mp4")
	if err := os.Symlink("real/published.mp4", linkOut); err != nil {
		t.Fatal(err)
	}
	r.editlyFail(t, nil, "CONFIRMATION_REQUIRED", 2, "compose", "title:Link", "--output", linkOut, "--clip-duration", "1", "--fast")
	r.editlyOK(t, nil, "compose", "title:Link", "--output", linkOut, "--force", "--clip-duration", "1", "--fast")
	if target, err := os.Readlink(linkOut); err != nil || target != "real/published.mp4" {
		t.Fatalf("symlink was not preserved: %q %v", target, err)
	}
	if !r.probe(t, r.path("real/published.mp4")).hasCodecType("video") {
		t.Fatalf("dangling symlink target was not rendered")
	}

	// Dash-prefixed clip and output filenames work safely.
	dashImg := r.path("-clip.png")
	if err := os.WriteFile(dashImg, rawImg, 0o600); err != nil {
		t.Fatal(err)
	}
	r.editlyOK(t, nil, "compose", "./-clip.png", "--output", "./-out.mp4", "--clip-duration", "1", "--fast")
	if !r.probe(t, r.path("-out.mp4")).hasCodecType("video") {
		t.Fatalf("dash-prefixed output was not rendered")
	}

	// Dry-run changes nothing on compose and render.
	dryOut := r.path("dry-never.mp4")
	out, errOut, exit := r.invoke(t, nil, "editly", "compose", "title:Dry", "--output", dryOut, "--dry-run")
	if exit != 0 {
		t.Fatalf("compose dry-run exited %d: %s %s", exit, out, errOut)
	}
	if _, err := os.Lstat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("compose dry-run created %s", dryOut)
	}
	if !bytes.Contains(out, []byte(`"pending_checks"`)) {
		t.Fatalf("compose dry-run missing pending_checks: %s", out)
	}
	drySpec := writeLiveFile(t, r.path("dry.json5"), `{ outPath: '`+dryOut+`', clips: [{ duration: 1, layers: [{ type: 'title', text: 'Dry' }] }] }`)
	rOut, rErr, rExit := r.invoke(t, nil, "editly", "render", drySpec, "--dry-run")
	if rExit != 0 {
		t.Fatalf("render dry-run exited %d: %s %s", rExit, rOut, rErr)
	}
	if _, err := os.Lstat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("render dry-run created %s", dryOut)
	}
	if !bytes.Contains(rOut, []byte(`"pending_checks"`)) {
		t.Fatalf("render dry-run missing pending_checks: %s", rOut)
	}
}
