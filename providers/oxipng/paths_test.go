package oxipng

import (
	"os"
	"testing"

	"github.com/pascalandy/nicely/providers/oxipng/client"
	"github.com/pascalandy/nicely/sdk/contract"
)

// TestPaths follows a link before "..", as the system does, and reads a name that starts with a hyphen.
func TestPaths(t *testing.T) {
	tool(t, "work")
	folder(t)
	put(t, "real/sub/inside.png", tagged())
	put(t, "real/up.png", tagged())
	put(t, "up.png", still(9))
	for link, target := range map[string]string{"dirlink": "real/sub", "real/sub/file.png": "../../b.png", "real/sub/loop": ".."} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	outside, err := os.ReadFile("sub/c.PNG")
	if err != nil {
		t.Fatal(err)
	}
	for _, dry := range []string{"true", "false"} {
		for _, pair := range [][2]string{{"dirlink/../up.png", "dirlink/../new.png"}, {"-dash.png", "-new.png"}} {
			v, _, _ := run(t, newCall(t, "optimize", flags{"dry-run": dry}, pair[0], pair[1]))
			if v.Exit != 0 {
				t.Errorf("%v, dry run %s: got %+v", pair, dry, v)
			}
		}
		// The two images below real/ are the whole work. The links in it lead to no third one.
		v, data, out := run(t, newCall(t, "replace", flags{"dry-run": dry, "recursive": "true", "force": "true"}, "dirlink/.."))
		if v.Exit != 0 || len(out.Results) != 3-map[string]int{"true": 1}[dry] {
			t.Errorf("dry run %s: got %+v %v %v", dry, v, data, out.Results)
		}
	}
	if shade(t, "real/new.png") != 100 {
		t.Error("the output followed the text of the path and not the link")
	}
	if after, err := os.ReadFile("sub/c.PNG"); err != nil || string(after) != string(outside) {
		t.Errorf("a file outside the folder changed: %v", err)
	}
	if v, _, _ := run(t, newCall(t, "estimate", flags{"recursive": "true"}, "none/..")); v != usage(client.CodeFileNotFound) {
		t.Errorf("got %+v", v)
	}
}

// TestTrailingBytes tells how many bytes after the end of an image the result lacks.
func TestTrailingBytes(t *testing.T) {
	tool(t, "work")
	folder(t)
	put(t, "tail.png", append(tagged(), "hidden"...))
	for _, want := range []int{6, 0} {
		_, _, out := run(t, newCall(t, "replace", flags{"force": "true"}, "tail.png"))
		if got := out.Results[0].Data.(fields)["trailing_removed"]; got != want {
			t.Errorf("got %v, want %d", got, want)
		}
	}
}

// TestSmallDepth counts the bits of a row, so a 1-bit image needs an eighth of a byte per pixel.
func TestSmallDepth(t *testing.T) {
	tool(t, "work")
	folder(t)
	header := []byte{0, 0, 0, 32, 0, 0, 0, 32, 1, 0, 0, 0, 0}
	bit := append([]byte(magic), piece("IHDR", header)...)
	bit = append(append(bit, piece("IDAT", pack(make([]byte, 32*5), 9))...), piece("IEND", nil)...)
	put(t, "bit.png", bit)
	// The 1024 pixels need 128 bytes.
	for limit, want := range map[string]contract.Verdict{"128": {}, "127": usage(client.CodeTooLarge)} {
		if v, _, _ := run(t, newCall(t, "estimate", flags{"max-raw-size": limit}, "bit.png")); v != want {
			t.Errorf("limit %s: got %+v, want %+v", limit, v, want)
		}
	}
}
