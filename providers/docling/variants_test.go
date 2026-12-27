package docling

import (
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

func TestLocalVariants(t *testing.T) {
	for _, tc := range []struct {
		input, format, flag, value, args, result string
		invalid                                  bool
	}{
		{"a.pdf", "md", "", "", "--pipeline native", "Quartz", false},
		{"-in.html", "chunks", "chunks-type", "hierarchical", "--chunks-type hierarchical", `{"chunk_index":0,"text":"Quartz"}`, false},
		{"-in.html", "chunks", "chunks-type", "hierarchical", "--chunks-type hierarchical", "{\"chunk_index\":0,\"text\":\"Quartz\"}\n{}", true},
	} {
		c, r, _ := setup(t, `case " $* " in *" $EXPECTED "*) ;; *) exit 1;; esac
`+output+`printf '%s' "$RESULT" > "$2"`)
		if err := os.WriteFile("a.pdf", []byte("%PDF-1.4"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("EXPECTED", tc.args)
		t.Setenv("RESULT", tc.result)
		c.Args[0] = tc.input
		c.Flags["to"] = tc.format
		if tc.flag != "" {
			c.Flags[tc.flag] = tc.value
		}
		got := r.Decide(handle(t.Context(), c))
		if tc.invalid {
			if got.Lead != contract.Runtime {
				t.Error(got)
			}
		} else if got.Exit != 0 {
			t.Error(got)
		}
	}
}

func TestUnsafeImages(t *testing.T) {
	c, r, _ := setup(t, "exit 1")
	c.Flags = map[string]string{"to": "json", "html-image-fetch": "local", "dry-run": "true"}
	if err := os.Symlink("kept", "link.png"); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"../x.png", "/x.png", "file:///x.png", "https://example.com/a.png", "//example.com/a.png", "link.png", "%2e%2e/x.png"} {
		if err := os.WriteFile("-in.html", []byte(`<img src="`+src+`">`), 0600); err != nil {
			t.Fatal(err)
		}
		for _, dry := range []string{"true", "false"} {
			c.Flags["dry-run"] = dry
			if got := r.Decide(handle(t.Context(), c)); got.Lead != "DOCLING_INVALID_INPUT" || got.Exit != 2 {
				t.Error(src, dry, got)
			}
		}
	}
}

func TestLocalPNG(t *testing.T) {
	c, r, _ := setup(t, `case " $* " in *" --html-image-fetch local --image-export-mode embedded "*) ;; *) exit 1;; esac
`+output+`read -r page < "$4" || :
case "$page" in *'src="data:image/png;base64,iVBORw0KGgo'*) ;; *) exit 1;; esac
printf '%s' "$RESULT" > "$2"`)
	f, err := os.Create("test.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("-in.html", []byte(`<p>Quartz</p><img src="test.png">`), 0600); err != nil {
		t.Fatal(err)
	}
	c.Flags = map[string]string{"to": "json", "html-image-fetch": "local"}
	t.Setenv("RESULT", `{"schema_name":"DoclingDocument","body":{},"version":"1","pictures":[{"image":{"uri":"data:image/png;base64,iVBORw0KGgo="}}]}`)
	if got := r.Decide(handle(t.Context(), c)); got.Exit != 0 {
		t.Error(got)
	}
}
