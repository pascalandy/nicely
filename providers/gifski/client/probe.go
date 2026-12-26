package client

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/pascalandy/nicely/sdk/provider"
	"github.com/pascalandy/nicely/sdk/wrap"
)

// video is what ffprobe tells about the picture of a video. A value of 0 is unknown.
type video struct {
	width, height int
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

// inspect reads the header of a video, because gifski ignores a rotation.
// Source: sources/gifski-probe.txt.
func (c Client) inspect(ctx context.Context, call provider.Call, path string) (video, error) {
	ended, problem := wrap.Exec(ctx, call, c.probe("-v", "error", "-select_streams", "V:0", "-show_entries",
		"stream=width,height:stream_side_data=rotation", "-of", "json", "-i", videoArg(path)))
	if problem != nil {
		return video{}, &WrapError{*problem}
	}
	if ended.Exit != 0 {
		return video{}, &InputError{Code: CodeVideoInvalid, Path: path}
	}
	var report struct {
		Streams []struct {
			Width, Height int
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
	v := video{width: s.Width, height: s.Height}
	for _, data := range s.SideData {
		v.rotated = v.rotated || math.Mod(data.Rotation, 360) != 0
	}
	return v, nil
}
