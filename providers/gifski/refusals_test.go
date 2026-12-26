package gifski

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

func own(code contract.Code) contract.Verdict {
	return contract.Verdict{Lead: code, Exit: contract.ExitUsage}
}

var runtime = contract.Verdict{Lead: contract.Runtime, Exit: contract.ExitRuntime}

func TestRefusesImages(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	raw := still(t, 4, 2)
	long := bytes.Clone(raw)
	long[8+25] = 0x7f // The length of the second chunk passes the end of the file.
	a, out, old := put(t, at("a.png"), raw), at("out.gif"), put(t, at("old.gif"), []byte("keep"))
	cut, text := put(t, at("cut.png"), raw[:len(raw)-4]), put(t, at("text.png"), []byte("hello"))
	empty, size := put(t, at("empty.png"), nil), put(t, at("long.png"), long)
	animated, wide := put(t, at("moving.png"), with(raw, "acTL", make([]byte, 8))), put(t, at("wide.png"), still(t, 5, 2))
	fifo := filepath.Join(t.TempDir(), "fifo") // The helper cannot protect a folder that holds a FIFO.
	if err := errors.Join(os.Mkdir(at("folder.gif"), 0o700), os.Symlink("old.gif", at("link.gif")), syscall.Mkfifo(fifo, 0o600)); err != nil {
		t.Fatal(err)
	}
	usage, image := own(contract.UsageInvalid), own("GIFSKI_IMAGE_INVALID")
	good, force := moving(t, 4, 2, 0, 5, 5), flags{"force": "true"}
	for _, tc := range []struct {
		name, script string
		made         []byte
		flags        flags
		args         []string
		want         contract.Verdict
	}{
		{"one image", save, good, nil, []string{out, a}, usage},
		{"missing image", save, good, nil, []string{out, a, at("none.png")}, usage},
		{"folder", save, good, nil, []string{out, a, dir}, usage},
		{"fifo", save, good, nil, []string{out, fifo, a}, usage},
		{"other extension", save, good, nil, []string{at("out.png"), a, a}, usage},
		{"missing parent", save, good, nil, []string{dir + "/none/../out.gif", a, a}, usage},
		{"folder output", save, good, force, []string{at("folder.gif"), a, a}, usage},
		{"link output", save, good, force, []string{at("link.gif"), a, a}, usage},
		{"output is an image", save, good, force, []string{old, a, old}, usage},
		{"low rate", save, good, flags{"fps": "0"}, []string{out, a, a}, usage},
		{"high rate", save, good, flags{"fps": "50.1"}, []string{out, a, a}, usage},
		{"no rate", save, good, flags{"fps": "NaN"}, []string{out, a, a}, usage},
		{"low quality", save, good, flags{"quality": "0"}, []string{out, a, a}, usage},
		{"high motion quality", save, good, flags{"motion-quality": "101"}, []string{out, a, a}, usage},
		{"low lossy quality", save, good, flags{"lossy-quality": "0"}, []string{out, a, a}, usage},
		{"no width", save, good, flags{"width": "0"}, []string{out, a, a}, usage},
		{"part of a pixel", save, good, flags{"height": "1.5"}, []string{out, a, a}, usage},
		{"low repeat", save, good, flags{"repeat": "-2"}, []string{out, a, a}, usage},
		{"short color", save, good, flags{"fixed-color": "abc"}, []string{out, a, a}, usage},
		{"wrong color", save, good, flags{"matte": "gggggg"}, []string{out, a, a}, usage},
		{"fast and extra", save, good, flags{"fast": "true", "extra": "true"}, []string{out, a, a}, usage},
		{"text", save, good, nil, []string{out, a, text}, image},
		{"empty", save, good, nil, []string{out, empty, a}, image},
		{"truncated", save, good, nil, []string{out, a, cut}, image},
		{"wrong chunk size", save, good, nil, []string{out, a, size}, image},
		{"gifski cannot decode", "echo \"error: Can't load " + a + ": invalid CRC encountered\" >&2; exit 1\n", good, nil, []string{out, a, a}, image},
		{"animated", save, good, nil, []string{out, a, animated}, own("GIFSKI_IMAGE_ANIMATED")},
		{"other size", save, good, nil, []string{out, a, wide}, own("GIFSKI_SIZE_MISMATCH")},
		{"occupied", save, good, nil, []string{old, a, a}, own(contract.ConfirmationRequired)},
		{"no gifski", "", good, nil, []string{out, a, a}, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}},
		{"unknown failure", "echo 'error: other' >&2; exit 1\n", good, force, []string{old, a, a}, runtime},
		{"no output", "exit 0\n", good, force, []string{old, a, a}, runtime},
		{"truncated output", save, good[:len(good)-6], force, []string{old, a, a}, runtime},
		{"no end", save, good[:len(good)-1], force, []string{old, a, a}, runtime},
		{"trailing data", save, append(bytes.Clone(good), 0), force, []string{old, a, a}, runtime},
		{"no GIF", save, raw, force, []string{old, a, a}, runtime},
		{"larger output", save, moving(t, 5, 2, 0, 5, 5), force, []string{old, a, a}, runtime},
		{"over the width", save, good, flags{"force": "true", "width": "3"}, []string{old, a, a}, runtime},
		{"over the height", save, good, flags{"force": "true", "height": "1"}, []string{old, a, a}, runtime},
		{"other repeat", save, good, flags{"force": "true", "repeat": "2"}, []string{old, a, a}, runtime},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tool(t, tc.script, tc.made)
			providertest.Refuses(t, Provider, call(t, "animate", tc.flags, tc.args...), tc.want, dir)
		})
	}
}

// TestRefusesVideos runs each report that sources/gifski-damage.txt shows for a bad video.
func TestRefusesVideos(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	in, out, whole := put(t, at("in.mp4"), []byte("video")), at("out.gif"), y4m("", 17)
	usage, video := own(contract.UsageInvalid), own("GIFSKI_VIDEO_INVALID")
	fails := func(line string) string { return save + "echo '" + line + "' >&2; exit 1\n" }
	warns := func(line string) string { return save + "echo '" + line + "' >&2\n" }
	for name, tc := range map[string]struct {
		script, input string
		flags         flags
		want          contract.Verdict
	}{
		"missing":           {save, at("none.mp4"), nil, usage},
		"slow":              {save, in, flags{"fast-forward": "0"}, usage},
		"fast":              {save, in, flags{"fast-forward": "1001"}, usage},
		"color space":       {save, in, flags{"y4m-color-override": "bt709"}, usage},
		"cut Y4M":           {save, put(t, at("cut.y4m"), whole[:len(whole)-1]), nil, video},
		"no Y4M frame":      {save, put(t, at("none.y4m"), whole[:22]), nil, video},
		"no Y4M frame mark": {save, put(t, at("mark.y4m"), append(bytes.Clone(whole), "more\n"...)), nil, video},
		"gray Y4M":          {save, put(t, at("gray.y4m"), y4m(" Cmono", 9)), nil, video},
		"deep Y4M":          {save, put(t, at("deep.y4m"), y4m(" C420p10", 34)), nil, video},
		"no Y4M":            {save, put(t, at("text.y4m"), []byte("hello\n")), nil, video},
		"sound":             {fails("error: The file has no video tracks"), in, nil, video},
		"unreadable":        {fails("error: Unable to open video file in.mp4: Invalid data found when processing input"), in, nil, video},
		"damaged":           {fails("error: Invalid data found when processing input"), in, nil, video},
		"no format":         {fails("error: ffmpeg format error"), in, nil, video},
		"no frame":          {fails("error: Found no usable frames to encode"), in, nil, video},
		"image":             {fails("error: Only a single image file was given as an input. This is not enough to make an animation."), in, nil, video},
		"early end":         {warns("[matroska,webm @ 0x1] File ended prematurely"), in, nil, video},
		"packet":            {warns("[avi @ 0x1] Packet corrupt (stream = 0, dts = 0)."), in, nil, video},
		"partial":           {warns("[mov,mp4 @ 0x1] stream 0, offset 0xa72: partial file"), in, nil, video},
		"block":             {warns("[mpeg4 @ 0x1] Error at MB: 5"), in, nil, video},
		"concealed":         {warns("[mpeg4 @ 0x1] concealing 8 DC, 8 AC, 8 MV errors in I frame"), in, nil, video},
		"unit":              {warns("[h264 @ 0x1] Invalid NAL unit size (1023 > 472)."), in, nil, video},
		"unknown":           {fails("error: File ended prematurely"), in, nil, runtime},
		"missing file":      {fails("error: Unable to open video file in.mp4: Permission denied"), in, nil, runtime},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script, moving(t, 4, 2, 0, 5))
			providertest.Refuses(t, Provider, call(t, "convert", tc.flags, tc.input, out), tc.want, dir)
		})
	}
}

func TestConflictKeepsTheOtherFile(t *testing.T) {
	dir := t.TempDir()
	in, target := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), filepath.Join(dir, "old.gif")
	for name, tc := range map[string]struct {
		flags flags
		old   bool
		want  contract.Verdict
	}{
		"replace": {flags{"force": "true"}, true, contract.Verdict{Lead: "GIFSKI_OUTPUT_CONFLICT", Exit: contract.ExitRuntime}},
		"create":  {nil, false, own(contract.ConfirmationRequired)},
	} {
		t.Run(name, func(t *testing.T) {
			_ = os.Remove(target)
			if tc.old {
				put(t, target, []byte("keep"))
			}
			tool(t, save+"/bin/rm -f '"+target+"'; echo raced > '"+target+"'\n", moving(t, 4, 2, 0, 5))
			if v, _ := run(t, call(t, "convert", tc.flags, in, target)); v != tc.want {
				t.Fatalf("got %+v", v)
			}
			if got, _ := os.ReadFile(target); string(got) != "raced\n" {
				t.Fatalf("output holds %q", got)
			}
			if entries, _ := os.ReadDir(dir); len(entries) != 2 {
				t.Fatalf("left %v", entries)
			}
		})
	}
}
