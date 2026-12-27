package client

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestInvalidList(t *testing.T) {
	for _, s := range []string{"1 Task\n", "broken\n--\nTODO: 1 of 1 tasks shown\n"} {
		if _, ok := parse("ls", s, nil); ok {
			t.Fatalf("accepted %q", s)
		}
	}
}

func TestConcurrentCreator(t *testing.T) {
	dir := t.TempDir() + "/new"
	if err := destination(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (lists{"todo.txt": "One\n"}).publish(dir); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	contents, err := os.ReadDir(dir)
	if err != nil || len(contents) != 0 {
		t.Fatalf("%v %v", contents, err)
	}
}
