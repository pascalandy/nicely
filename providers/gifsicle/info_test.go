package gifsicle

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
)

const report = `cat <<'END'
* in-0.gif 2 images
  logical screen 5x4
  global color table [4]
  |   0: #FF0000       1: #00FF00       2: #0000FF       3: #000000
  background 0
  loop forever
  + image #0 5x4
    compressed size 9
    delay 0.10s
  + image #1 5x4
    compressed size 9
    disposal asis delay 0.10s
END
`

func TestInfo(t *testing.T) {
	in := put(t, filepath.Join(t.TempDir(), "in.gif"), animation(t, 5, 0, 1))
	script := strings.Replace(report, "cat ", "/bin/cat ", 1)
	tool(t, script, nil)
	v, data := run(t, call(t, "info", nil, in))
	if v.Exit != 0 || data["frames"] != 2 || data["compressed_bytes"] != 18 || data["table_colors"] != 4 || data["loop_count"] != 0 {
		t.Fatalf("got %+v, %v", v, data)
	}
	for _, change := range [][2]string{{"5x4\n  global", "6x4\n  global"}, {"\nEND", "\n  end extension 0xC8\nEND"}, {"0.10s", "0.30s"}, {"loop forever", "loop count 3"}, {"image #1", "picture 1"}} {
		tool(t, strings.Replace(script, change[0], change[1], 1), nil)
		if v, _ := run(t, call(t, "info", nil, in)); v.Lead != contract.Runtime || v.Exit != contract.ExitRuntime {
			t.Errorf("%v: got %+v", change, v)
		}
	}
}

// TestInfoComments skips an empty comment as gifsicle does, and reads the text from the file.
func TestInfoComments(t *testing.T) {
	raw := animation(t, 5, 0, 1)
	in := put(t, filepath.Join(t.TempDir(), "in.gif"), append(raw[:len(raw)-1:len(raw)-1], "\x21\xfe\x00\x21\xfe\x03\xc3\xa9!\x00\x3b"...))
	tool(t, strings.Replace(strings.Replace(report, "cat ", "/bin/cat ", 1), "\nEND", "\n  end comment \\303\\251!\nEND", 1), nil)
	v, data := run(t, call(t, "info", nil, in))
	if texts, _ := data["comment_texts"].([]string); v.Exit != 0 || len(texts) != 1 || texts[0] != "é!" {
		t.Fatalf("got %+v, %v", v, data["comment_texts"])
	}
}

// TestInfoExtensions counts as gifsicle does: a buffer block is dropped, and a name after the last frame is a name.
func TestInfoExtensions(t *testing.T) {
	raw := animation(t, 5, 0, 1)
	in := put(t, filepath.Join(t.TempDir(), "in.gif"), append(raw[:len(raw)-1:len(raw)-1], "\x21\xff\x0bNETSCAPE2.0\x05\x02\x00\x00\x01\x00\x00\x21\xce\x02ab\x00\x3b"...))
	tool(t, strings.Replace(strings.Replace(report, "cat ", "/bin/cat ", 1), "\nEND", "\n  end extension 0xCE\nEND", 1), nil)
	if v, data := run(t, call(t, "info", nil, in)); v.Exit != 0 || data["names"] != 1 || data["extensions"] != 0 {
		t.Fatalf("got %+v, %v", v, data)
	}
	// A name before a frame belongs to that frame.
	at := bytes.Index(raw, []byte("\x2c\x00\x00\x00\x00"))
	named := append(append(raw[:at:at], "\x21\xce\x02ab\x00\x21\xce\x00"...), raw[at:len(raw)-1]...)
	// gifsicle lists none of these blocks, which have no data or no application name.
	put(t, in, append(named, "\x21\xce\x00\x21\xc8\x00\x21\xff\x0bXMP DataXMP\x00\x21\xff\x00\x01x\x00\x3b"...))
	tool(t, strings.Replace(report, "cat ", "/bin/cat ", 1), nil)
	if v, data := run(t, call(t, "info", nil, in)); v.Exit != 0 || data["names"] != 1 || data["extensions"] != 0 {
		t.Fatalf("a named frame: got %+v, %v", v, data)
	}
	tool(t, save, append(raw[:len(raw)-1:len(raw)-1], "\x21\xc8\x01x\x00\x3b"...))
	if v, _ := run(t, call(t, "extension", map[string]string{"number": "200", "data": "x"}, in, in+".out.gif")); v.Exit != 0 {
		t.Fatalf("one more extension: got %+v", v)
	}
}
