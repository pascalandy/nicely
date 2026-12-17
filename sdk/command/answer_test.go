package command

import (
	"os"
	"sync"
	"testing"

	"github.com/pascalandy/nicely/sdk/i18n"
)

// Err reads the first write error while a failed write records it. This
// happens when a handler that outlives its time writes while the provider
// answers (#47). just race runs this test under the race detector, which fails it
// when the mutex of Output is gone (#52). Each round uses a new Output, so
// the detector sees each write beside the read that races with it.
func TestOutputErrDuringFailedWrites(t *testing.T) {
	// A file opened read-only refuses every write.
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	for range 100 {
		out := NewOutput(file)
		var wg sync.WaitGroup
		wg.Go(func() { _, _ = out.Write([]byte("lost")) })
		wg.Go(func() { _ = out.Err() })
		wg.Wait()
		if out.Err() == nil {
			t.Fatal("Err reported no error after a write that failed")
		}
	}
}

// A handler that printed nothing gets the default text. Used must therefore
// tell an untouched output from a write, or from a program that got the file.
func TestOutputUsed(t *testing.T) {
	file, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	out := NewOutput(file)
	if _, _ = out.Write(nil); out.Used() {
		t.Fatal("an empty write counts as output")
	}
	if _, _ = out.Write([]byte("text")); !out.Used() {
		t.Fatal("a write does not count as output")
	}
	if out = NewOutput(file); out.File() == nil || !out.Used() {
		t.Fatal("a program that got the file may have written")
	}
}

// Done names the plain keys in the order of their names and leaves lists,
// objects and null to the JSON answer.
func TestDone(t *testing.T) {
	catalogs, err := i18n.Load(i18n.Locales())
	if err != nil {
		t.Fatal(err)
	}
	p := catalogs.Printer("en")
	data := map[string]any{"path": "out.pdf", "pages": 3, "ok": true, "args": []string{"a"}, "meta": map[string]any{"k": 1}, "none": nil}
	if got, want := Done(p, false, data), "Done.\nok: true\npages: 3\npath: out.pdf\n"; got != want {
		t.Fatalf("Done = %q, want %q", got, want)
	}
	for _, data := range []any{nil, "text", []int{1}} {
		if got, want := Done(p, true, data), "Dry run: nothing was changed.\n"; got != want {
			t.Fatalf("Done(%v) = %q, want %q", data, got, want)
		}
	}
}
