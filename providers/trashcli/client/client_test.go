package client

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestCheckMount(t *testing.T) {
	points := []string{"/", "/data", "/data/work/bind", "/data/work/a b"}
	for _, tc := range []struct {
		name        string
		folder      bool
		item, trash string
		want        error
	}{
		{"one mount", true, "/data/work/in", "/data/home", nil},
		{"folder on another mount", true, "/data/work/bind/in", "/data/home", errNoTrash},
		{"file on another mount", false, "/data/work/bind/in", "/data/home", nil},
		{"mounted item", false, "/data/work/bind", "/data/home", errProtected},
		{"folder that holds a mount", true, "/data/work", "/data/home", errProtected},
		{"same start of a name", true, "/data/work/bin", "/data/home", nil},
	} {
		if err := checkMount(tc.folder, tc.item, tc.trash, points); !errors.Is(err, tc.want) {
			t.Fatalf("%s: got %v", tc.name, err)
		}
	}
	if found, err := mountPoints(); err != nil || mountOf("/", found) != "/" {
		t.Fatalf("got %v %v", found, err)
	}
}

// TestTimeLimit proves that a trash-put without an end stops, and that the file stays.
func TestTimeLimit(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root)
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, "data"))
	note, started := filepath.Join(root, "note"), filepath.Join(root, "started")
	fake := "#!/bin/sh\n[ \"$1\" = --version ] && { echo 0.24.5.26; exit; }\n: > '" + started + "'\nwhile :; do :; done\n"
	for path, text := range map[string]string{note: "note", filepath.Join(root, "trash-put"): fake} {
		if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := os.ReadFile("../manifest.toml")
	if err != nil {
		t.Fatal(err)
	}
	target, err := inspect(note, false)
	if err != nil {
		t.Fatal(err)
	}
	const limit = 2 * time.Second
	start := time.Now()
	_, err = Client{Manifest: manifest, Limit: limit}.Put(t.Context(), provider.Call{}, Request{Path: note}, target)
	var wrapped *WrapOutcomeError
	if !errors.As(err, &wrapped) || wrapped.Outcome.Errors[0].Code != contract.Runtime || time.Since(start) < limit {
		t.Fatalf("got %v after %s", err, time.Since(start))
	}
	for _, path := range []string{note, started} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLimitOfTheFallback(t *testing.T) {
	const size = 90 * copyPerSec
	if got := (Client{}).limit(Request{}, size); got != moveLimit {
		t.Fatalf("got %s", got)
	}
	if got := (Client{}).limit(Request{HomeFallback: true}, size); got != moveLimit+90*time.Second {
		t.Fatalf("got %s", got)
	}
}
