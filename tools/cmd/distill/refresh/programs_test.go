package refresh

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

// A saved receipt covers the second programs that ran. Another version or other bytes need a fresh run.
func TestSecondPrograms(t *testing.T) {
	second := func(version string) string {
		return "[[programs]]\nexecutable='gs'\nversion='" + version + "'\n[[sources]]"
	}
	with := func(old, next string) Request {
		files := snapshot("1", "page-count", "invalid-pdf")
		if next != "" {
			edit(files, "inventory.toml", "[[sources]]", second(next))
		}
		r := request(files)
		if old == "" {
			return r
		}
		// Pin the second program in the approved inventory, then pin that inventory in the selection.
		approved := r.Old.(fstest.MapFS)
		before := hash(approved["inventory.toml"].Data)
		edit(approved, "inventory.toml", "[[sources]]", second(old))
		edit(approved, "selection.toml", before, hash(approved["inventory.toml"].Data))
		pin := hash(approved["selection.toml"].Data)
		edit(approved, "progress.toml", r.SelectionSHA256, pin)
		r.SelectionSHA256 = pin
		return r
	}
	for name, r := range map[string]Request{"added": with("", "1"), "removed": with("1", "")} {
		if _, err := Compare(r); err == nil {
			t.Errorf("%s: accepted another set of second programs", name)
		}
	}
	r := with("1", "1")
	r.Evidence = proof(t, r)
	got, err := Compare(r)
	if err != nil || got.Verdict != "widen" {
		t.Fatalf("same second program: %+v %v", got, err)
	}
	stale := func(name string, r Request) {
		t.Helper()
		got, err := Compare(r)
		d := got.Jobs["page-count"].Diagnostic
		if err != nil || got.Verdict != "update" || d == nil || d.Field != "tool" {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	newer := with("1", "2")
	newer.Evidence = r.Evidence
	stale("new version", newer)
	if err := os.WriteFile(filepath.Join(r.Evidence.Workspace.Dir(), "gs"), []byte("other"), 0o700); err != nil {
		t.Fatal(err)
	}
	stale("other bytes", r)
}
