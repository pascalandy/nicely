package zip

import (
	"archive/zip"
	"bytes"
	"os"
	"runtime"
	"slices"
	"testing"
)

func TestListExactNames(t *testing.T) {
	names := []string{"ascii", "café", "cafe\u0301", "東京/", "東京/é", "東京/à"}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for i, name := range names {
		// Match the Unix origin of archives created by Info-ZIP. Apple's
		// UnZip transcodes DOS names even when the UTF-8 flag is set.
		h := &zip.FileHeader{Name: name, NonUTF8: i%2 == 0}
		h.SetMode(0o600)
		if _, err := w.CreateHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, script string
		ok           bool
	}{
		{"exact", "printf 'ascii\\ncafé\\ncafé\\n東京/\\n東京/é\\n東京/à\\n'", true},
		{"reordered", "printf 'ascii\\ncafé\\ncafé\\n東京/\\n東京/à\\n東京/é\\n'", false},
		{"lossy", "printf 'ascii\\ncaf??\\ncafe??\\n??????/\\n??????/??\\n??????/??\\n'", false},
		{"failed", "exit 10", false},
		{"system", "", true},
	} {
		if tc.name == "system" && (runtime.GOOS != "darwin" || os.Getenv("NCLY_DISTILL_LIVE") != "1") {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			c := setup(t, tc.script)
			if tc.name == "system" {
				t.Setenv("PATH", "/usr/bin")
			}
			if err := os.WriteFile("in.zip", buf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			c.Path, c.Args = "zip list", []string{"in.zip"}
			out := handle(t.Context(), c)
			if (len(out.Errors) == 0) != tc.ok {
				t.Fatalf("unexpected outcome: %+v", out)
			}
			if tc.ok && !slices.Equal(out.Data.(fields)["entries"].([]string), names) {
				t.Fatalf("entries: %v", out.Data)
			}
		})
	}
}
