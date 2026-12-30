package client

import (
	"os"
	"testing"
	"time"

	"github.com/pascalandy/nicely/sdk/platform"
	"github.com/pascalandy/nicely/sdk/provider"
)

func TestHardLinkedDestinations(t *testing.T) {
	dir := t.TempDir()
	first, second := dir+"/a.ics", dir+"/b.ics"
	if err := os.WriteFile(first, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	var plans []destination
	for _, path := range []string{first, second} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		plans = append(plans, destination{out: platform.FileOutput{Path: path, Replace: true}, data: []byte("new"), old: previous{info: info, data: []byte("old")}})
	}
	time.Sleep(20 * time.Millisecond)
	if _, problem := publishAll(t.Context(), provider.Call{}, dir, plans); problem != nil {
		t.Fatal(problem.Errors)
	}
	for _, name := range []string{first, second} {
		if data, err := os.ReadFile(name); err != nil || len(data) == 0 || string(data) == "old" {
			t.Fatalf("did not replace %s: %v", name, err)
		}
	}
}
