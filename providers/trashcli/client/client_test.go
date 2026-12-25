package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestCheckMount(t *testing.T) {
	here, there := mount{id: 1}, mount{id: 2}
	for _, tc := range []struct {
		name        string
		folder      bool
		item, trash mount
		want        error
	}{
		{"one mount", true, here, here, nil},
		{"folder on another mount", true, here, there, errNoTrash},
		{"file on another mount", false, here, there, nil},
		{"mounted folder", true, mount{id: 1, root: true}, here, errProtected},
		{"mounted file", false, mount{id: 1, root: true}, here, errProtected},
	} {
		if err := checkMount(tc.folder, tc.item, tc.trash); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v", tc.name, err)
		}
	}
}

// TestTimeLimit proves that a trash-put without an end stops, and that the file stays.
func TestTimeLimit(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	note := filepath.Join(root, "note")
	for path, text := range map[string]string{note: "note", filepath.Join(root, "trash-put"): "#!/bin/sh\nwhile :; do :; done\n"} {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	target, err := inspect(note, false)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = Client{Limit: 200 * time.Millisecond}.Put(t.Context(), provider.Call{}, Request{Path: note}, target)
	if err == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("got %v after %s", err, time.Since(start))
	}
	if _, err := os.Lstat(note); err != nil {
		t.Fatal(err)
	}
}
