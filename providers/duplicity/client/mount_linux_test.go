package client

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMountSpellingCannotProveSeparation(t *testing.T) {
	// Model a lookup of MIRROR returning the ID of the mount listed as mirror.
	const table = "1 0 0:1 / / rw - ext4 /dev/root rw\n" +
		"2 1 0:1 /data/src/sub /data/mirror rw - ext4 /dev/root rw\n"
	if sameMountTree(table, t.TempDir(), 1, 2) {
		t.Fatal("case variant of a mount bypassed source inspection")
	}
}

func TestMountsRequiringSourceWalk(t *testing.T) {
	work := t.TempDir()
	source := filepath.Join(work, "src")
	if err := os.Mkdir(source, 0o700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(work, "SRC-alias")
	if err := os.Symlink(source, alias); err != nil {
		t.Fatal(err)
	}
	const root = "1 0 0:1 / / rw - ext4 /dev/root rw\n"
	for _, tc := range []struct {
		name, point string
		safe        bool
	}{
		{"sibling", work + "/out", true},
		{"similar-prefix", work + "/src2", true},
		{"nested", source + "/sub", false},
		{"nested-alias", alias + "/sub", false},
		{"unresolved-parent", work + "/missing/sub", false},
		{"escaped", source + "/a\\040b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := root + "2 1 0:1 /data " + tc.point + " rw - ext4 /dev/root rw\n"
			if got := sameMountTree(table, source, 1, 1); got != tc.safe {
				t.Fatalf("same mount tree = %v", got)
			}
		})
	}
	if sameMountTree(root, source, 2, 2) || sameMountTree(root+"incomplete\n", source, 1, 1) {
		t.Fatal("missing or incomplete mount information accepted")
	}
}
