package handbrake

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestLiveReviewFixesS1ToS3(t *testing.T) {
	r := newLiveRun(t)
	sample, _, _ := r.sampleMKV(t)

	realDir := r.path("real")
	subDir := filepath.Join(realDir, "sub")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	dirLink := r.path("dir-link")
	if err := os.Symlink(subDir, dirLink); err != nil {
		t.Fatal(err)
	}

	t.Run("S1 dir-symlink parent traversal cannot overwrite source", func(t *testing.T) {
		victim := filepath.Join(realDir, "victim.mkv")
		data, err := os.ReadFile(sample)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(victim, data, 0o600); err != nil {
			t.Fatal(err)
		}
		before := sha256.Sum256(data)
		aliased := dirLink + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "victim.mkv"

		r.fail(t, "USAGE_INVALID", 2, "encode", victim, aliased, "--encoder", "x264", "--quality", "10", "--force", "--dry-run")
		r.fail(t, "USAGE_INVALID", 2, "encode", victim, aliased, "--encoder", "x264", "--encoder-preset", "ultrafast", "--quality", "10", "--force")

		afterBytes, err := os.ReadFile(victim)
		if err != nil {
			t.Fatal(err)
		}
		if sha256.Sum256(afterBytes) != before {
			t.Fatal("victim.mkv was modified")
		}
	})

	t.Run("S2 dangling relative symlink publishes to intended directory", func(t *testing.T) {
		dangling := r.path("dangling-preset.json")
		if err := os.Symlink("dir-link/../dangling-target.json", dangling); err != nil {
			t.Fatal(err)
		}
		r.handbrake(t, "preset", "write", "Dangling", dangling, "--force", "--dry-run")
		got := liveDecode[struct {
			Output string `json:"output"`
			Bytes  int64  `json:"bytes"`
		}](t, r.handbrake(t, "preset", "write", "Dangling", dangling, "--force"))
		liveEqual(t, got.Output, dangling)
		if got.Bytes <= 0 {
			t.Fatalf("expected positive preset bytes, got %d", got.Bytes)
		}
		if _, err := os.Stat(r.path("dangling-target.json")); !os.IsNotExist(err) {
			t.Fatal("preset was mistakenly written to root instead of real/")
		}
		raw, err := os.ReadFile(dangling)
		if err != nil {
			t.Fatalf("dangling symlink remains unreadable after publish: %v", err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("published preset is not valid JSON: %v", err)
		}
	})

	t.Run("S3 deterministic validation fires before dry-run", func(t *testing.T) {
		out := r.path("queue-out.mkv")
		queueFile := liveWrite(t, r.path("minimal-queue.json"),
			`[{"Job":{"Source":{"Path":"`+sample+`"},"Destination":{"File":"`+out+`"}}}]`)
		r.fail(t, "USAGE_INVALID", 2, "queue", "run", queueFile, "--handbrake-verbose", "3", "--dry-run")
		r.fail(t, "USAGE_INVALID", 2, "queue", "run", queueFile, "--handbrake-verbose", "3")

		blankOut := r.path("blank.json")
		r.fail(t, "USAGE_INVALID", 2, "preset", "write", "   ", blankOut, "--dry-run")
		r.fail(t, "USAGE_INVALID", 2, "preset", "write", "   ", blankOut)
	})
}
