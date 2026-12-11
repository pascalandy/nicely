package client

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// LevelsResult holds parsed per-frame detection values from `auto-editor levels`.
type LevelsResult struct {
	Input    string    `json:"input"`
	Method   string    `json:"method"`
	Timebase string    `json:"timebase"`
	Display  string    `json:"display"`
	Values   []float64 `json:"values"`
}

// Levels extracts per-frame detection values from one media file.
func (c *Client) Levels(ctx context.Context, input string, opts LevelsOpts, timeout time.Duration) (LevelsResult, error) {
	if err := ValidateInputFile(input, "input"); err != nil {
		return LevelsResult{}, err
	}
	optArgs, err := BuildLevelsArgs(opts)
	if err != nil {
		return LevelsResult{}, err
	}
	args := append([]string{"levels", safeFileArg(input)}, optArgs...)
	raw, _, err := c.invoke(ctx, invokeOpts{input: input, output: largeOutput, timeout: timeout}, args...)
	if err != nil {
		return LevelsResult{}, err
	}
	values, err := parseLevels(string(raw.stdout))
	if err != nil {
		return LevelsResult{}, err
	}
	method := opts.Edit
	if method == "" {
		method = "audio"
	}
	tb := opts.Timebase
	if tb == "" {
		tb = "30"
	}
	display := opts.Display
	if display == "" {
		display = "float"
	}
	return LevelsResult{Input: input, Method: method, Timebase: tb, Display: display, Values: values}, nil
}

func parseLevels(text string) ([]float64, error) {
	started := false
	values := []float64{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !started {
			if line == "@start" {
				started = true
				continue
			}
			return nil, malformed("levels output")
		}
		v, err := strconv.ParseFloat(line, 64)
		if err != nil {
			return nil, malformed("levels output")
		}
		values = append(values, v)
	}
	if !started {
		return nil, malformed("levels output")
	}
	return values, nil
}

// SubtitleCue represents one subtitle entry from `auto-editor subdump --json`.
type SubtitleCue struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
	Text  string  `json:"text"`
}

// SubtitleTrack represents one subtitle track from `auto-editor subdump --json`.
type SubtitleTrack struct {
	Stream int           `json:"stream"`
	Codec  string        `json:"codec"`
	Cues   []SubtitleCue `json:"cues"`
}

// SubdumpFile holds subtitle tracks extracted from one media file.
type SubdumpFile struct {
	Path   string          `json:"path"`
	Tracks []SubtitleTrack `json:"tracks"`
}

// Subdump dumps embedded text subtitles as typed JSON.
func (c *Client) Subdump(ctx context.Context, files []string) ([]SubdumpFile, error) {
	if len(files) == 0 {
		return nil, &UsageError{Name: "input", HintKey: "required", Reason: "at least one input file is required"}
	}
	args := []string{"subdump"}
	safePaths := make([]string, len(files))
	for i, path := range files {
		if err := ValidateInputFile(path, "input"); err != nil {
			return nil, err
		}
		safePaths[i] = safeFileArg(path)
		args = append(args, safePaths[i])
	}
	args = append(args, "--json")
	raw, _, err := c.invoke(ctx, invokeOpts{input: files[0], output: largeOutput}, args...)
	if err != nil {
		return nil, err
	}
	var decoded map[string]*[]rawSubtitleTrack
	if err := json.Unmarshal(raw.stdout, &decoded); err != nil {
		return nil, malformed("subdump JSON")
	}
	out := make([]SubdumpFile, 0, len(files))
	for i, orig := range files {
		rawTracks, ok := decoded[safePaths[i]]
		if !ok {
			rawTracks, ok = decoded[orig]
		}
		if !ok || rawTracks == nil {
			return nil, malformed("subdump JSON")
		}
		tracks := make([]SubtitleTrack, 0, len(*rawTracks))
		for _, rt := range *rawTracks {
			if rt.Stream == nil || *rt.Stream < 0 || rt.Codec == nil || rt.Cues == nil {
				return nil, malformed("subdump JSON")
			}
			cues := make([]SubtitleCue, 0, len(*rt.Cues))
			for _, rc := range *rt.Cues {
				if rc.Start == nil || rc.End == nil || rc.Text == nil {
					return nil, malformed("subdump JSON")
				}
				cues = append(cues, SubtitleCue{Start: *rc.Start, End: *rc.End, Text: *rc.Text})
			}
			tracks = append(tracks, SubtitleTrack{Stream: *rt.Stream, Codec: *rt.Codec, Cues: cues})
		}
		out = append(out, SubdumpFile{Path: orig, Tracks: tracks})
	}
	return out, nil
}

type rawSubtitleCue struct {
	Start *float64 `json:"start"`
	End   *float64 `json:"end"`
	Text  *string  `json:"text"`
}

type rawSubtitleTrack struct {
	Stream *int              `json:"stream"`
	Codec  *string           `json:"codec"`
	Cues   *[]rawSubtitleCue `json:"cues"`
}
