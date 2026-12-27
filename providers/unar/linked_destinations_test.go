package unar

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/provider"
)

func TestHardLinkedDestinations(t *testing.T) {
	out := t.TempDir()
	source := put(t, t.TempDir()+"/in.zip", "archive")
	tool(t, `printf hello > "$5/a"; printf other > "$5/b"`)
	first, second := out+"/a", out+"/b"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	c := provider.Call{Path: "unar extract", Args: []string{source, out}, Flags: map[string]string{"overwrite": "true", "force": "true"}, Printer: printer(t), JSON: true}
	if outcome := run(t.Context(), c); len(outcome.Errors) != 0 {
		t.Fatal(outcome.Errors)
	}
	for _, name := range []string{first, second} {
		if data, err := os.ReadFile(name); err != nil || len(data) == 0 || string(data) == "old" {
			t.Fatalf("did not replace %s: %v", name, err)
		}
	}
}

func TestWriterDuringExtraction(t *testing.T) {
	out := t.TempDir()
	source := put(t, t.TempDir()+"/in.zip", "archive")
	path := put(t, out+"/a", "original")
	tool(t, `printf other > "`+path+`"; printf result > "$5/a"`)
	c := provider.Call{Path: "unar extract", Args: []string{source, out}, Flags: map[string]string{"overwrite": "true", "force": "true"}, Printer: printer(t), JSON: true}
	if o := run(t.Context(), c); len(o.Errors) == 0 {
		t.Fatal("allowed competing edit")
	}
	if data, e := os.ReadFile(path); e != nil || string(data) != "other" {
		t.Fatal(string(data), e)
	}
}
