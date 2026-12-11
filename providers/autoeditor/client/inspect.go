package client

import (
	"context"
	"encoding/json"
	"strings"
)

// VideoStream represents one video stream in `auto-editor info --json`.
type VideoStream struct {
	Codec            string  `json:"codec"`
	FPS              string  `json:"fps"`
	Resolution       []int   `json:"resolution"`
	AspectRatio      []int   `json:"aspect_ratio"`
	PixelAspectRatio string  `json:"pixel_aspect_ratio"`
	Duration         float64 `json:"duration"`
	PixFmt           string  `json:"pix_fmt"`
	Timebase         string  `json:"timebase"`
	Bitrate          int64   `json:"bitrate"`
	Lang             string  `json:"lang"`
}

// AudioStream represents one audio stream in `auto-editor info --json`.
type AudioStream struct {
	Codec      string  `json:"codec"`
	Layout     string  `json:"layout"`
	SampleRate int     `json:"samplerate"`
	Duration   float64 `json:"duration"`
	Bitrate    int64   `json:"bitrate"`
	Lang       string  `json:"lang"`
	Decodable  bool    `json:"decodable"`
}

// SubtitleStream represents one subtitle stream in `auto-editor info --json`.
type SubtitleStream struct {
	Duration float64 `json:"duration"`
	CodecID  int     `json:"codec_id"`
	Lang     string  `json:"lang"`
}

// ContainerInfo represents container metadata in `auto-editor info --json`.
type ContainerInfo struct {
	Duration float64 `json:"duration"`
	Bitrate  int64   `json:"bitrate"`
}

// MediaInfo is the typed metadata for one media file.
type MediaInfo struct {
	Path                string           `json:"path"`
	Type                string           `json:"type"`
	RecommendedTimebase string           `json:"recommended_timebase"`
	Video               []VideoStream    `json:"video"`
	Audio               []AudioStream    `json:"audio"`
	Subtitle            []SubtitleStream `json:"subtitle"`
	Container           ContainerInfo    `json:"container"`
}

type rawContainerInfo struct {
	Duration *float64 `json:"duration"`
	Bitrate  *int64   `json:"bitrate"`
}

type rawMediaInfo struct {
	Type                *string              `json:"type"`
	RecommendedTimebase *string              `json:"recommendedTimebase"`
	Video               *[]rawVideoStream    `json:"video"`
	Audio               *[]rawAudioStream    `json:"audio"`
	Subtitle            *[]rawSubtitleStream `json:"subtitle"`
	Container           *rawContainerInfo    `json:"container"`
}

// InfoMedia inspects one or more media files and absorbs the exit-lies gap.
func (c *Client) InfoMedia(ctx context.Context, files []string) ([]MediaInfo, error) {
	if len(files) == 0 {
		return nil, &UsageError{Name: "input", HintKey: "required", Reason: "at least one input file is required"}
	}
	args := []string{"info"}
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
	var decoded map[string]rawMediaInfo
	if err := json.Unmarshal(raw.stdout, &decoded); err != nil {
		return nil, malformed("info JSON")
	}
	results := make([]MediaInfo, 0, len(files))
	for i, orig := range files {
		entry, ok := decoded[safePaths[i]]
		if !ok {
			entry, ok = decoded[orig]
		}
		if !ok || entry.Type == nil || *entry.Type == "" {
			return nil, malformed("info JSON")
		}
		if *entry.Type == "invalid" {
			return nil, &InvalidMediaError{Path: orig, Reason: "auto-editor reported invalid media"}
		}
		if entry.RecommendedTimebase == nil || *entry.RecommendedTimebase == "" ||
			entry.Video == nil || entry.Audio == nil || entry.Subtitle == nil ||
			entry.Container == nil || entry.Container.Duration == nil || entry.Container.Bitrate == nil {
			return nil, malformed("info JSON")
		}
		videoStreams, err := decodeVideoStreams(*entry.Video)
		if err != nil {
			return nil, err
		}
		audioStreams, err := decodeAudioStreams(*entry.Audio)
		if err != nil {
			return nil, err
		}
		subtitleStreams, err := decodeSubtitleStreams(*entry.Subtitle)
		if err != nil {
			return nil, err
		}
		results = append(results, MediaInfo{
			Path:                orig,
			Type:                *entry.Type,
			RecommendedTimebase: *entry.RecommendedTimebase,
			Video:               videoStreams,
			Audio:               audioStreams,
			Subtitle:            subtitleStreams,
			Container: ContainerInfo{
				Duration: *entry.Container.Duration,
				Bitrate:  *entry.Container.Bitrate,
			},
		})
	}
	return results, nil
}

// FormatListResult holds usable encoders, decoders, or codecs for a container.
type FormatListResult struct {
	Kind     string   `json:"kind"`
	Ext      string   `json:"ext"`
	Video    []string `json:"video"`
	Audio    []string `json:"audio"`
	Subtitle []string `json:"subtitle"`
	Other    []string `json:"other"`
}

// InfoFormats queries encoders, decoders, or codecs for a container extension.
func (c *Client) InfoFormats(ctx context.Context, kind, ext string) (FormatListResult, error) {
	flagMap := map[string]string{
		"encoders": "-encoders",
		"decoders": "-decoders",
		"codecs":   "-codecs",
	}
	flag, ok := flagMap[kind]
	if !ok {
		return FormatListResult{}, &UsageError{Name: "kind", HintKey: "usage", Reason: "unknown format list kind"}
	}
	ext = strings.TrimPrefix(strings.TrimSpace(ext), ".")
	if ext == "" || ext[0] == '-' {
		return FormatListResult{}, &UsageError{Name: "ext", HintKey: "extension", Reason: "container extension is required"}
	}
	raw, _, err := c.invoke(ctx, invokeOpts{output: smallOutput}, "info", flag, ext)
	if err != nil {
		return FormatListResult{}, err
	}
	return parseFormatList(kind, ext, string(raw.stdout))
}

func parseFormatList(kind, ext, text string) (FormatListResult, error) {
	res := FormatListResult{
		Kind: kind, Ext: ext,
		Video: []string{}, Audio: []string{}, Subtitle: []string{}, Other: []string{},
	}
	seen := 0
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			return FormatListResult{}, malformed("format list")
		}
		items := splitCSV(val)
		switch strings.TrimSpace(key) {
		case "v":
			res.Video = items
			seen |= 1
		case "a":
			res.Audio = items
			seen |= 2
		case "s":
			res.Subtitle = items
			seen |= 4
		case "other":
			res.Other = items
			seen |= 8
		default:
			return FormatListResult{}, malformed("format list")
		}
	}
	if seen != 15 {
		return FormatListResult{}, malformed("format list")
	}
	return res, nil
}

func splitCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// DescEntry holds description metadata for one media file.
type DescEntry struct {
	Path           string `json:"path"`
	HasDescription bool   `json:"has_description"`
	Description    string `json:"description"`
}

// Desc reads description metadata per file and absorbs desc's exit-lies gap.
func (c *Client) Desc(ctx context.Context, files []string) ([]DescEntry, error) {
	if len(files) == 0 {
		return nil, &UsageError{Name: "input", HintKey: "required", Reason: "at least one input file is required"}
	}
	entries := make([]DescEntry, 0, len(files))
	for _, path := range files {
		if err := ValidateInputFile(path, "input"); err != nil {
			return nil, err
		}
		raw, _, err := c.invoke(ctx, invokeOpts{input: path, output: smallOutput}, "desc", safeFileArg(path))
		if err != nil {
			return nil, err
		}
		trimmed := strings.TrimSpace(string(raw.stdout))
		if trimmed == "" {
			return nil, &InvalidMediaError{Path: path, Reason: "auto-editor desc produced empty output for invalid media"}
		}
		if trimmed == "No description." {
			entries = append(entries, DescEntry{Path: path, HasDescription: false, Description: ""})
		} else {
			entries = append(entries, DescEntry{Path: path, HasDescription: true, Description: trimmed})
		}
	}
	return entries, nil
}
