package qpdf

import (
	"os"
	"testing"
)

func TestDistantNumberIsNotAnInputCollision(t *testing.T) {
	f := localFiles(t)
	dir := t.TempDir()
	for _, cmd := range []string{"page split", "json write"} {
		out := dir + "/out.pdf"
		if cmd == "json write" {
			out = dir + "/out.json"
		}
		name := dir + "/out-10.pdf"
		if cmd == "json write" {
			name = dir + "/stream-10"
		}
		if err := os.Link(f.input, name); err != nil {
			t.Fatal(err)
		}
		c := testCall(t, cmd, f.input, out)
		c.Flags["force"] = "true"
		c.Flags["dry-run"] = "true"
		if cmd == "json write" {
			c.Flags["stream-data"] = "file"
			c.Flags["stream-prefix"] = dir + "/stream"
		}
		assertCore(t, runTestCall(t, c), "", 0)
	}
}
