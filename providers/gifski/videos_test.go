package gifski

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pascalandy/nicely/sdk/contract"
	"github.com/pascalandy/nicely/sdk/providertest"
)

// TestRefusesVideos runs each report that sources/gifski-damage.txt shows for a bad video.
func TestRefusesVideos(t *testing.T) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	in, out, whole := put(t, at("in.mp4"), []byte("video")), at("out.gif"), y4m("", 17)
	gif := put(t, at("in.gif"), moving(t, 40, 30, 0, 5, 5))
	usage, video := own(contract.UsageInvalid), own("GIFSKI_VIDEO_INVALID")
	fails := func(line string) string { return save + "echo '" + line + "' >&2; exit 1\n" }
	warns := func(line string) string { return save + "echo '" + line + "' >&2\n" }
	for name, tc := range map[string]struct {
		script, input string
		flags         flags
		want          contract.Verdict
		probe         string // The script of the fake ffprobe, in place of a plain report.
	}{
		"missing":           {save, at("none.mp4"), nil, usage, ""},
		"slow":              {save, in, flags{"fast-forward": "0"}, usage, ""},
		"fast":              {save, in, flags{"fast-forward": "1001"}, usage, ""},
		"color space":       {save, in, flags{"y4m-color-override": "bt709"}, usage, ""},
		"cut Y4M":           {save, put(t, at("cut.y4m"), whole[:len(whole)-1]), nil, video, ""},
		"no Y4M frame":      {save, put(t, at("none.y4m"), whole[:22]), nil, video, ""},
		"no Y4M frame mark": {save, put(t, at("mark.y4m"), append(bytes.Clone(whole), "more\n"...)), nil, video, ""},
		"gray Y4M":          {save, put(t, at("gray.y4m"), y4m(" Cmono", 9)), nil, video, ""},
		"deep Y4M":          {save, put(t, at("deep.y4m"), y4m(" C420p10", 34)), nil, video, ""},
		"other name":        {save, put(t, at("cut.yuv"), whole[:len(whole)-1]), nil, video, ""},
		"joined Y4M mark":   {save, put(t, at("joined.y4m"), bytes.Replace(whole, []byte("FRAME\n"), []byte("FRAMEjunk\n"), 1)), nil, video, ""},
		"huge Y4M":          {save, put(t, at("huge.y4m"), []byte("YUV4MPEG2 W2147483647 H2147483647 F10:1 C444\nFRAME\n")), nil, video, ""},
		"Y4M rate":          {fails("error: y4m contains invalid data: General parsing error"), in, nil, video, ""},
		"Y4M header":        {fails("error: Error parsing y4m header"), in, nil, video, ""},
		"rate of a GIF":     {save, gif, flags{"fps": "5"}, usage, ""},
		"usual rate, GIF":   {save, gif, flags{"fps": "20"}, usage, ""},
		"GIF header":        {save, put(t, at("head.gif"), []byte("GIF89a")), nil, video, ""},
		"GIF version":       {save, put(t, at("version.gif"), bytes.Replace(moving(t, 4, 2, 0, 5), []byte("GIF89a"), []byte("GIF80a"), 1)), nil, video, ""},
		"GIF screen width":  {save, put(t, at("width.gif"), bytes.Replace(moving(t, 4, 2, 0, 5, 5), []byte("GIF89a\x04"), []byte("GIF89a\x03"), 1)), nil, video, ""},
		"GIF screen height": {save, put(t, at("height.gif"), bytes.Replace(moving(t, 4, 2, 0, 5, 5), []byte("GIF89a\x04\x00\x02"), []byte("GIF89a\x04\x00\x01"), 1)), nil, video, ""},
		"GIF code":          {fails("error: invalid code in LZW stream"), gif, nil, video, ""},
		"GIF code size":     {fails("error: invalid minimal code size"), gif, nil, video, ""},
		"GIF block":         {fails("error: unknown block type encountered"), gif, nil, video, ""},
		"GIF control":       {fails("error: control extension has wrong length"), gif, nil, video, ""},
		"GIF extension":     {fails("error: unknown extension block encountered"), gif, nil, video, ""},
		"narrow GIF":        {save, gif, flags{"width": "1"}, usage, ""},
		"narrow Y4M":        {save, put(t, at("wide.y4m"), []byte("YUV4MPEG2 W4 H1 F10:1 C444\nFRAME\n"+strings.Repeat("a", 12))), flags{"width": "1"}, usage, ""},
		"cut GIF":           {fails("error: unexpected end of file"), gif, nil, video, ""},
		"damaged GIF":       {fails("error: image truncated"), gif, nil, video, ""},
		"no video":          {save, in, nil, video, "exit 1"},
		"no report":         {save, in, nil, runtime, "echo text"},
		"no ffprobe":        {save, in, nil, contract.Verdict{Lead: contract.PrereqMissing, Exit: contract.ExitHuman}, " "},
		"turned left":       {save, in, nil, own("GIFSKI_VIDEO_ROTATED"), says(`"side_data_list":[{},{"rotation":90}]`)},
		"upside down":       {save, in, nil, own("GIFSKI_VIDEO_ROTATED"), says(`"side_data_list":[{"rotation":-180}]`)},
		"no height left":    {save, in, flags{"width": "1"}, usage, says(`"width":40,"height":30`)},
		"no width left":     {save, in, flags{"height": "1"}, usage, says(`"width":30,"height":40`)},
		"sound":             {fails("error: The file has no video tracks"), in, nil, video, ""},
		"unreadable":        {fails("error: Unable to open video file in.mp4: Invalid data found when processing input"), in, nil, video, ""},
		"damaged":           {fails("error: Invalid data found when processing input"), in, nil, video, ""},
		"no format":         {fails("error: ffmpeg format error"), in, nil, video, ""},
		"no frame":          {fails("error: Found no usable frames to encode"), in, nil, video, ""},
		"image":             {fails("error: Only a single image file was given as an input. This is not enough to make an animation."), in, nil, video, ""},
		"early end":         {warns("[matroska,webm @ 0x1] File ended prematurely"), in, nil, video, ""},
		"packet":            {warns("[avi @ 0x1] Packet corrupt (stream = 0, dts = 0)."), in, nil, video, ""},
		"partial":           {warns("[mov,mp4 @ 0x1] stream 0, offset 0xa72: partial file"), in, nil, video, ""},
		"block":             {warns("[mpeg4 @ 0x1] Error at MB: 5"), in, nil, video, ""},
		"concealed":         {warns("[mpeg4 @ 0x1] concealing 8 DC, 8 AC, 8 MV errors in I frame"), in, nil, video, ""},
		"unit":              {warns("[h264 @ 0x1] Invalid NAL unit size (1023 > 472)."), in, nil, video, ""},
		"unknown":           {fails("error: File ended prematurely"), in, nil, runtime, ""},
		"missing file":      {fails("error: Unable to open video file in.mp4: Permission denied"), in, nil, runtime, ""},
	} {
		t.Run(name, func(t *testing.T) {
			tool(t, tc.script, moving(t, 4, 2, 0, 5))
			if tc.probe != "" {
				probe(t, strings.TrimSpace(tc.probe))
			}
			providertest.Refuses(t, Provider, call(t, "convert", tc.flags, tc.input, out), tc.want, dir)
		})
	}
}

// TestChangeDuringTheInspection writes into the output before gifski starts.
func TestChangeDuringTheInspection(t *testing.T) {
	dir := t.TempDir()
	in, target := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), put(t, filepath.Join(dir, "old.gif"), []byte("keep"))
	tool(t, save, moving(t, 4, 2, 0, 5))
	for _, want := range []string{"keeplate\n", "late\n"} {
		probe(t, "echo late >> '"+target+"'\n"+says(`"width":4,"height":2`))
		if v, _ := run(t, call(t, "convert", flags{"force": "true"}, in, target)); v.Lead != "GIFSKI_OUTPUT_CONFLICT" {
			t.Fatalf("got %+v", v)
		}
		if got, _ := os.ReadFile(target); string(got) != want {
			t.Fatalf("output holds %q", got)
		}
		_ = os.Remove(target)
	}
}

// TestRefusesBeforeTheConfirmation tells what is wrong with a call before it asks to replace a file.
func TestRefusesBeforeTheConfirmation(t *testing.T) {
	dir := t.TempDir()
	in, old := put(t, filepath.Join(dir, "in.mp4"), []byte("video")), put(t, filepath.Join(dir, "old.gif"), []byte("keep"))
	cut := put(t, filepath.Join(dir, "cut.gif"), []byte("GIF89a"))
	tool(t, save, moving(t, 4, 2, 0, 5))
	for _, tc := range []struct {
		input, fps string
		want       contract.Code
	}{{in, "99", contract.UsageInvalid}, {cut, "", "GIFSKI_VIDEO_INVALID"}, {in, "", contract.ConfirmationRequired}} {
		if v, _ := run(t, call(t, "convert", flags{"fps": tc.fps}, tc.input, old)); v.Lead != tc.want {
			t.Errorf("%+v: got %+v", tc, v)
		}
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
