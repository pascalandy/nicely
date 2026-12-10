package qpdf

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestLivePublication(t *testing.T) {
	l := newLive(t)
	file := l.write("stable.pdf", "--deterministic-id")
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"qpdf", "pdf", "write", "--input", l.path("source.pdf"), "--output", file, "--force", "--deterministic-id"}
	data := l.call(0, append(args, "--dry-run")...)
	var plan struct {
		Pending []json.RawMessage `json:"pending_checks"`
	}
	if json.Unmarshal(data, &plan) != nil || len(plan.Pending) == 0 {
		t.Fatalf("missing pending checks %s", data)
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("dry run changed an existing output")
	}
	data = l.call(0, args...)
	var result struct {
		Changed bool `json:"changed"`
	}
	if json.Unmarshal(data, &result) != nil || result.Changed {
		t.Fatalf("identical output was changed %s", data)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("output permissions are not private: %v", err)
	}
}
