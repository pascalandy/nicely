package autoeditor

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/providers/autoeditor/client"
)

func TestLiveDryRunDoesNotMutate(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "dry_src.mp4", "")

	for _, tc := range []struct {
		name string
		out  string
		args []string
	}{
		{"edit", r.path("dry_edit.mp4"), []string{"edit", clip, "--output", r.path("dry_edit.mp4"), "--dry-run"}},
		{"export", r.path("dry_exp.v3"), []string{"export", clip, "--format", "v3", "--output", r.path("dry_exp.v3"), "--dry-run"}},
		{"clip-sequence", r.path("dry_seq.mp4"), []string{"clip-sequence", clip, "--output", r.path("dry_seq.mp4"), "--dry-run"}},
		{"edit-url", r.path("dry_url.mp4"), []string{"edit-url", "https://example.invalid/v", "--output", r.path("dry_url.mp4"), "--dry-run"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := liveDecode[struct {
				DryRun        bool           `json:"dry_run"`
				PendingChecks []pendingCheck `json:"pending_checks"`
			}](t, r.autoeditor(t, tc.args...))
			liveEqual(t, plan.DryRun, true)
			if len(plan.PendingChecks) == 0 {
				t.Fatalf("missing pending_checks for %s", tc.name)
			}
			if _, err := os.Stat(tc.out); !os.IsNotExist(err) {
				t.Fatalf("dry-run mutated %s: %v", tc.out, err)
			}
		})
	}

	// Timeline export extensions are refused in edit, and media extensions in export.
	r.fail(t, "USAGE_INVALID", 2, "edit", clip, "--output", r.path("bad.v3"), "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "edit", clip, "--output", r.path("bad.xml"))
	r.fail(t, "USAGE_INVALID", 2, "export", clip, "--format", "premiere", "--output", r.path("bad.mp4"), "--dry-run")
	r.fail(t, "USAGE_INVALID", 2, "export", clip, "--format", "premiere", "--output", r.path("bad.mp4"))
}

func TestLiveStagedWriteModeAndSymlink(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "mode_src.mp4", "")
	output := r.path("mode_out.mp4")

	control := r.path("mode-control")
	if err := os.WriteFile(control, nil, 0o666); err != nil {
		t.Fatal(err)
	}
	r.autoeditor(t, "edit", clip, "--output", output)
	liveEqual(t, livePerm(t, output), livePerm(t, control))

	if err := os.Chmod(output, 0o640); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "edit", clip, "--output", output)
	r.autoeditor(t, "edit", clip, "--output", output, "--force")
	liveEqual(t, livePerm(t, output), os.FileMode(0o640))

	realDir := r.path("real")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	relTarget := filepath.Join("real", "linked_out.mp4")
	dangling := r.path("dangling_out.mp4")
	liveSymlink(t, relTarget, dangling)
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "edit", clip, "--output", dangling)
	r.autoeditor(t, "edit", clip, "--output", dangling, "--force")
	liveCheckLink(t, dangling, relTarget)
	assertValidMedia(t, r, r.path(relTarget))

	// Forced clip-sequence deletes only stale contiguous 0-based clips, keeping non-contiguous user files.
	staleBase := r.path("stale.mp4")
	for i := range 6 {
		if err := os.WriteFile(r.path(fmt.Sprintf("stale-%d.mp4", i)), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	userFile := r.path("stale-2024.mp4")
	if err := os.WriteFile(userFile, []byte("precious user data"), 0o600); err != nil {
		t.Fatal(err)
	}
	drySeq := liveDecode[struct {
		PendingChecks        []pendingCheck `json:"pending_checks"`
		ExistingFiles        []string       `json:"existing_files"`
		ConfirmationRequired bool           `json:"confirmation_required"`
	}](t, r.autoeditor(t, "clip-sequence", clip, "--output", staleBase, "--dry-run"))
	liveEqual(t, drySeq.ConfirmationRequired, true)
	liveEqual(t, len(drySeq.ExistingFiles), 7)
	foundStaleCheck := false
	for _, check := range drySeq.PendingChecks {
		if check.ID == "autoeditor.stale_clips" {
			foundStaleCheck = true
		}
	}
	if !foundStaleCheck {
		t.Fatalf("missing autoeditor.stale_clips pending check: %#v", drySeq.PendingChecks)
	}
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "clip-sequence", clip, "--output", staleBase)
	seqRes := liveDecode[client.ClipSequenceResult](t, r.autoeditor(t, "clip-sequence", clip, "--output", staleBase, "--force"))
	liveEqual(t, len(seqRes.Files), 2)
	liveEqual(t, len(seqRes.Removed), 4)
	for i := 2; i < 6; i++ {
		if _, err := os.Stat(r.path(fmt.Sprintf("stale-%d.mp4", i))); !os.IsNotExist(err) {
			t.Fatalf("stale clip stale-%d.mp4 remained after forced clip-sequence", i)
		}
	}
	if got, err := os.ReadFile(userFile); err != nil || string(got) != "precious user data" {
		t.Fatalf("unrelated user file stale-2024.mp4 was modified or deleted: %v %q", err, got)
	}

	// Staged directories must be removed after a failed render.
	silent := r.silentClip(t, "stage_silent.mp4")
	r.fail(t, client.CodeEmptyTimeline, 1, "edit", silent, "--output", r.path("stage_fail.mp4"))
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if _, isStage := strings.CutPrefix(entry.Name(), ".ncly-autoeditor-"); isStage {
			t.Fatalf("leftover staging directory: %s", entry.Name())
		}
	}
}

func TestLiveSymlinkParentAndSidecarSafety(t *testing.T) {
	r := newLiveRun(t)
	clip := r.sampleClip(t, "safe_src.mp4", "")

	// Dash-prefixed relative input filename is safely passed.
	dash := r.path("-dash.mp4")
	srcBytes, err := os.ReadFile(clip)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dash, srcBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	dashOut := r.path("from_dash.mp4")
	r.autoeditor(t, "edit", "--output", dashOut, "--", "-dash.mp4")
	assertValidMedia(t, r, dashOut)

	// Output inside a relative directory starting with '--' stages safely.
	if err := os.MkdirAll(r.path("--dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	r.autoeditor(t, "edit", clip, "--output=--dir/o.mp4")
	assertValidMedia(t, r, r.path("--dir/o.mp4"))

	// Directory symlink `..` alias must not overwrite input.
	if err := os.MkdirAll(r.path("tree/sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	victim := r.path("tree/victim.mp4")
	if err := os.WriteFile(victim, srcBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	liveSymlink(t, "tree/sub", r.path("dir-link"))
	r.fail(t, "USAGE_INVALID", 2, "edit", victim, "--output", r.path("dir-link")+"/../victim.mp4", "--force")
	if got, err := os.ReadFile(victim); err != nil || !bytes.Equal(got, srcBytes) {
		t.Fatalf("victim input changed after refused symlink-parent alias")
	}

	// Clip-sequence symlink alias guard.
	liveSymlink(t, victim, r.path("tree/seq-0.mp4"))
	r.fail(t, "USAGE_INVALID", 2, "clip-sequence", victim, "--output", r.path("dir-link")+"/../seq.mp4", "--force")
	if got, err := os.ReadFile(victim); err != nil || !bytes.Equal(got, srcBytes) {
		t.Fatalf("victim input changed after refused clip-sequence alias")
	}

	// Sibling subtitle sidecar staging and overwrite confirmation.
	subVideo := r.path("with_sidecar.mp4")
	if err := os.WriteFile(subVideo, srcBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	srtContent := "1\n00:00:00,000 --> 00:00:01,000\nLine one\n\n2\n00:00:03,000 --> 00:00:04,000\nLine two\n"
	if err := os.WriteFile(r.path("with_sidecar.srt"), []byte(srtContent), 0o600); err != nil {
		t.Fatal(err)
	}
	sideOut := r.path("retimed.mp4")
	sideSRT := r.path("retimed.srt")
	if err := os.WriteFile(sideSRT, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.fail(t, "CONFIRMATION_REQUIRED", 2, "edit", subVideo, "--output", sideOut)
	if got, err := os.ReadFile(sideSRT); err != nil || string(got) != "keep me" {
		t.Fatalf("existing sidecar modified without --force")
	}
	scRes := liveDecode[client.EditResult](t, r.autoeditor(t, "edit", subVideo, "--output", sideOut, "--force"))
	if len(scRes.Sidecars) != 1 || scRes.Sidecars[0] != sideSRT {
		t.Fatalf("expected published sidecar %s, got %v", sideSRT, scRes.Sidecars)
	}
	if got, err := os.ReadFile(sideSRT); err != nil || string(got) == "keep me" {
		t.Fatalf("sidecar not retimed on --force")
	}

	// Invalid output symlinks must fail cleanly without touching the links.
	if err := os.WriteFile(r.path("regular"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, target string }{
		{"dangling-missing", "missing/out.mp4"},
		{"loop", "loop"},
		{"non-dir", "regular/out.mp4"},
	} {
		link := r.path(tc.name)
		liveSymlink(t, tc.target, link)
		r.fail(t, "USAGE_INVALID", 2, "edit", clip, "--output", link, "--force")
		liveCheckLink(t, link, tc.target)
	}
}

func liveSymlink(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

func liveCheckLink(t *testing.T, path, target string) {
	t.Helper()
	got, err := os.Readlink(path)
	if err != nil {
		t.Fatal(err)
	}
	liveEqual(t, got, target)
}

func livePerm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}
