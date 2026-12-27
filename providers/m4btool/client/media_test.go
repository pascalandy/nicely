package client

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTruncatedMedia(t *testing.T) {
	data, err := os.ReadFile("../live.json")
	if err != nil {
		t.Fatal(err)
	}
	var plan struct{ Fixtures map[string]string }
	if err = json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.mp3", "book.m4b"} {
		b, err := base64.StdEncoding.DecodeString(plan.Fixtures[name])
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name)
		for _, size := range []int{len(b), len(b) / 2, len(b) - 50} {
			if err = os.WriteFile(path, b[:size], 0o600); err != nil {
				t.Fatal(err)
			}
			if complete(path) != (size == len(b)) {
				t.Fatalf("%s size %d", name, size)
			}
		}
	}
}

func TestInterveningDirectory(t *testing.T) {
	dir := t.TempDir()
	stage := filepath.Join(dir, "stage")
	dst := filepath.Join(dir, "new")
	for _, path := range []string{stage, dst} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if publishDir(stage, dst) == nil {
		t.Fatal("replaced intervening directory")
	}
	after, err := os.Stat(dst)
	if err != nil || !os.SameFile(before, after) {
		t.Fatal("destination changed")
	}
}
