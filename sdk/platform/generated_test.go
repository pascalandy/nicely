package platform

import (
	"os"
	"testing"
)

func TestGeneratedAliasRequiresIdentity(t *testing.T) {
	d := t.TempDir()
	listed := "old-1.pdf"
	candidate := "out-1.pdf"
	must(t, os.WriteFile(d+"/"+listed, []byte("original"), 0o600))
	valid := func(name string) bool { return name == candidate }
	matches := func() bool { return MatchesGenerated(d, listed, "out-", ".pdf", valid) }
	if matches() {
		t.Fatal("absent candidate matched")
	}
	must(t, os.Link(d+"/"+listed, d+"/"+candidate))
	if !matches() {
		t.Fatal("missed another spelling of the same file")
	}
	must(t, os.Remove(d+"/"+candidate))
	must(t, os.WriteFile(d+"/"+candidate, []byte("another file"), 0o600))
	if matches() {
		t.Fatal("a different file matched")
	}
}
