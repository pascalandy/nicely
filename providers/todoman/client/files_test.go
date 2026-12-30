package client

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestConcurrentCreator(t *testing.T) {
	dir := t.TempDir()
	input, output := dir+"/-input", dir+"/-output"
	if err := os.Mkdir(input, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := destinationShape(input, output); err != nil {
		t.Fatal(err)
	}
	if err := destinationOccupied(output); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(output, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := destinationOccupied(output); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	if err := (calendar{lists: map[string]bool{"A": true}}).publish(output); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	contents, err := os.ReadDir(output)
	if err != nil || len(contents) != 0 {
		t.Fatalf("%v %v", contents, err)
	}
}

func TestPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(dir+"/one/two", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir+"/one/two", dir+"/link"); err != nil {
		t.Fatal(err)
	}
	if err := destinationShape(dir+"/one/two", dir+"/link/../out"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		dir + "/one/missing/../out",
		dir + "/one/two/out",
		dir + "/one/-",
		dir + "/one/.",
		dir + "/one/..",
		dir + "/one/out/",
	} {
		if err := destinationShape(dir+"/one/two", bad); err == nil {
			t.Fatalf("accepted invalid destination %q", bad)
		}
	}
	if err := os.Symlink(dir+"/one", dir+"/one/two/task.ics"); err != nil {
		t.Fatal(err)
	}
	if _, err := load(dir + "/one"); err == nil {
		t.Fatal("accepted task symlink")
	}
}

func TestSymlinkListDir(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(root+"/A", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root+"/A", root+"/Link"); err != nil {
		t.Fatal(err)
	}
	if _, err := load(root); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("accepted symlink list dir: %v", err)
	}
}
