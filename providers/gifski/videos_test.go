package gifski

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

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
