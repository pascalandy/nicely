package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func setupDirSymlinkFixture(t *testing.T) (root, realDir, dirLink string) {
	t.Helper()
	root = t.TempDir()
	realDir = filepath.Join(root, "real")
	subDir := filepath.Join(realDir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dirLink = filepath.Join(root, "dir-link")
	if err := os.Symlink(subDir, dirLink); err != nil {
		t.Fatal(err)
	}
	return root, realDir, dirLink
}

func TestValidateDistinctPathsDirSymlinkParentTraversal(t *testing.T) {
	_, realDir, dirLink := setupDirSymlinkFixture(t)
	victim := filepath.Join(realDir, "victim.mkv")
	if err := os.WriteFile(victim, []byte("original-media"), 0o600); err != nil {
		t.Fatal(err)
	}
	aliased := dirLink + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "victim.mkv"

	err := ValidateDistinctPaths(victim, aliased, "output")
	var usage *UsageError
	if !errors.As(err, &usage) || usage.HintKey != "same_path" {
		t.Fatalf("ValidateDistinctPaths(%q, %q) = %v, want same_path UsageError", victim, aliased, err)
	}
}

func TestValidateQueueJobsDetectsDirSymlinkAliases(t *testing.T) {
	root, realDir, dirLink := setupDirSymlinkFixture(t)
	victim := filepath.Join(realDir, "victim.mkv")
	other := filepath.Join(root, "other.mkv")
	for _, p := range []string{victim, other} {
		if err := os.WriteFile(p, []byte("media"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	aliasedVictim := dirLink + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "victim.mkv"
	err := ValidateQueueJobs([]QueueJobPaths{{Input: victim, Output: aliasedVictim}})
	var usage *UsageError
	if !errors.As(err, &usage) || usage.HintKey != "queue_conflict" {
		t.Fatalf("expected queue_conflict for aliased source, got %v", err)
	}

	dangling := filepath.Join(root, "dangling-out.mkv")
	if err := os.Symlink("dir-link/../shared.mkv", dangling); err != nil {
		t.Fatal(err)
	}
	err = ValidateQueueJobs([]QueueJobPaths{
		{Input: victim, Output: dangling},
		{Input: other, Output: filepath.Join(realDir, "shared.mkv")},
	})
	if !errors.As(err, &usage) || usage.HintKey != "queue_conflict" {
		t.Fatalf("expected queue_conflict for dangling aliased outputs, got %v", err)
	}
}

func TestDanglingRelativeSymlinkPublishesToResolvedTarget(t *testing.T) {
	root, realDir, _ := setupDirSymlinkFixture(t)
	dangling := filepath.Join(root, "dangling-preset.json")
	if err := os.Symlink("dir-link/../dangling-target.json", dangling); err != nil {
		t.Fatal(err)
	}
	staged, err := stageOutput(dangling)
	if err != nil {
		t.Fatalf("stageOutput(%q) failed: %v", dangling, err)
	}
	defer staged.cleanup()

	wantDest, err := filepath.EvalSymlinks(realDir)
	if err != nil {
		t.Fatal(err)
	}
	wantDest = filepath.Join(wantDest, "dangling-target.json")
	if staged.dest != wantDest {
		t.Fatalf("staged.dest = %q, want %q", staged.dest, wantDest)
	}
	if err := os.WriteFile(staged.path, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := staged.publish(t.Context(), true); err != nil {
		t.Fatalf("publish failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "dangling-target.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected wrong-directory target created at %s", filepath.Join(root, "dangling-target.json"))
	}
	got, err := os.ReadFile(dangling)
	if err != nil {
		t.Fatalf("reading published symlink %q failed: %v", dangling, err)
	}
	if string(got) != `{"ok":true}` {
		t.Fatalf("published content = %q, want %q", got, `{"ok":true}`)
	}
}

func TestDanglingSymlinkThroughMissingDirectoryFails(t *testing.T) {
	root, _, _ := setupDirSymlinkFixture(t)
	badLink := filepath.Join(root, "bad-dangling.json")
	if err := os.Symlink("missing/../real/target.json", badLink); err != nil {
		t.Fatal(err)
	}
	err := ValidateOutputFile(badLink, "output")
	var usage *UsageError
	if !errors.As(err, &usage) || usage.HintKey != "output_directory" {
		t.Fatalf("ValidateOutputFile(%q) = %v, want output_directory UsageError", badLink, err)
	}
}

func TestValidateVerboseAndPresetName(t *testing.T) {
	neg, high, ok := -1, 3, 2
	for _, bad := range []*int{&neg, &high} {
		var usage *UsageError
		if err := ValidateVerbose(bad); !errors.As(err, &usage) || usage.Name != "handbrake-verbose" {
			t.Fatalf("ValidateVerbose(%d) = %v, want UsageError", *bad, err)
		}
	}
	if err := ValidateVerbose(&ok); err != nil {
		t.Fatalf("ValidateVerbose(2) = %v, want nil", err)
	}
	for _, blank := range []string{"", "   ", "\t\n"} {
		var usage *UsageError
		if err := ValidatePresetName(blank); !errors.As(err, &usage) || usage.Name != "name" {
			t.Fatalf("ValidatePresetName(%q) = %v, want UsageError", blank, err)
		}
	}
}
