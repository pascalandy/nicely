package client

import (
	"errors"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/platform"
)

func TestPassOneConflict(t *testing.T) {
	dir := t.TempDir()
	for _, path := range []string{"in.pdf", "out.pdf", "pass.pdf"} {
		if err := os.WriteFile(dir+"/"+path, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
for out;do :;done
echo result > "$out"
echo conflict > "` + dir + `/pass.pdf"
`
	if err := os.WriteFile(dir+"/qpdf", []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, err := NewDirect().LinearizeWithPass1(t.Context(), SimpleWriteReq{Input: dir + "/in.pdf", Output: dir + "/out.pdf"}, dir+"/pass.pdf")
	if !errors.Is(err, platform.ErrOutputChanged) {
		t.Fatal(err)
	}
	if b, e := os.ReadFile(dir + "/out.pdf"); e != nil || string(b) != "original" {
		t.Fatalf("primary changed: %q %v", b, e)
	}
}
