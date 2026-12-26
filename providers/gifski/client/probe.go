package client

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// video is what ffprobe tells about the picture of a video. A value of 0 is unknown.
type video struct {
	width, height int
	seconds       float64
	rotated       bool
}

// videoArg keeps FFmpeg from reading the start of a name such as 12:30.mp4 as a protocol.
func videoArg(path string) string {
	if filepath.IsAbs(path) || strings.HasPrefix(path, "./") {
		return path
	}
	return "./" + path
}

func (c Client) probe(args ...string) wrap.Program {
	return wrap.Program{Name: "ffprobe", Args: args, Manifest: c.Manifest, OutputLimit: stderrLimit, Env: map[string]string{"LC_ALL": "C"}}
}

// inspect reads the header of a video, because gifski ignores a rotation and hides the loss of a part.
// Source: sources/gifski-probe.txt.
func (c Client) inspect(ctx context.Context, call provider.Call, path string) (video, error) {
	ended, problem := wrap.Exec(ctx, call, c.probe("-v", "error", "-select_streams", "V:0", "-show_entries",
		"stream=width,height,duration:stream_tags=DURATION:stream_side_data=rotation", "-of", "json", "-i", videoArg(path)))
	if problem != nil {
		return video{}, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return video{}, &InputError{Code: CodeVideoInvalid, Path: path}
	}
	var report struct {
		Streams []struct {
			Width, Height int
			Duration      string
			Tags          struct{ Duration string }
			SideData      []struct{ Rotation float64 } `json:"side_data_list"`
		}
	}
	if err := json.Unmarshal(ended.Stdout, &report); err != nil {
		return video{}, fmt.Errorf("the report of ffprobe is no JSON: %w", err)
	}
	if len(report.Streams) == 0 {
		return video{}, nil
	}
	s := report.Streams[0]
	v := video{width: s.Width, height: s.Height, seconds: seconds(s.Duration)}
	if v.seconds == 0 {
		v.seconds = seconds(s.Tags.Duration)
	}
	for _, data := range s.SideData {
		v.rotated = v.rotated || math.Mod(data.Rotation, 360) != 0
	}
	return v, nil
}

// seconds reads 4.5 or 00:00:04.5, and gives 0 for another text.
func seconds(text string) float64 {
	total := 0.0
	for part := range strings.SplitSeq(text, ":") {
		n, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0
		}
		total = total*60 + n
	}
	return total
}
