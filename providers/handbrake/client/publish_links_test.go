package client

import (
	"os"
	"testing"
	"time"
)

// Queue validation rejects known aliases. The publisher must still handle a pair sharing an inode at staging.
func TestQueueHardLinks(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a.mkv", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(dir+"/a.mkv", dir+"/b.mkv"); err != nil {
		t.Fatal(err)
	}
	var files []*stagedOutput
	for _, name := range []string{"a.mkv", "b.mkv"} {
		f, err := stageOutput(dir + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(f.cleanup)
		if err := os.WriteFile(f.path, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	// The change time can stay constant within one filesystem tick.
	time.Sleep(20 * time.Millisecond)
	if err := publishAll(t.Context(), files, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.mkv", "b.mkv"} {
		if got, err := os.ReadFile(dir + "/" + name); err != nil || string(got) != name {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}
