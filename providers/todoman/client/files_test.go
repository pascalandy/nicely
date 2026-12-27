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
	if err := destination(input, output); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(output, 0o700); err != nil {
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
	if err := destination(dir+"/one/two", dir+"/link/../out"); err != nil {
		t.Fatal(err)
	}
	if err := destination(dir+"/one/two", dir+"/one/missing/../out"); err == nil {
		t.Fatal("accepted missing parent")
	}
	if err := destination(dir+"/one", dir+"/one/out"); err == nil {
		t.Fatal("accepted nested output")
	}
	if err := os.Symlink(dir+"/one", dir+"/one/two/task.ics"); err != nil {
		t.Fatal(err)
	}
	if _, err := load(dir + "/one"); err == nil {
		t.Fatal("accepted task symlink")
	}
}
