package client

import (
	"context"
	"fmt"
	"strconv"
)

type ScanReq struct {
	Input               string
	Title               *int
	MainFeature         bool
	MinDuration         *int
	MaxDuration         *int
	KeepDuplicateTitles bool
	Previews            string
	NoDVDNav            bool
	Verbose             *int
}

type ColorInfo struct {
	BitDepth          int    `json:"bit_depth"`
	ChromaSubsampling string `json:"chroma_subsampling"`
	Range             int    `json:"range"`
	Primary           int    `json:"primary"`
	Transfer          int    `json:"transfer"`
	Matrix            int    `json:"matrix"`
}

type ChapterInfo struct {
	Index           int    `json:"index"`
	Name            string `json:"name"`
	DurationSeconds int    `json:"duration_seconds"`
	DurationTicks   int64  `json:"duration_ticks"`
}

type AudioTrackInfo struct {
	TrackNumber   int    `json:"track_number"`
	CodecName     string `json:"codec_name"`
	Language      string `json:"language"`
	LanguageCode  string `json:"language_code"`
	Name          string `json:"name,omitempty"`
	Description   string `json:"description"`
	ChannelCount  int    `json:"channel_count"`
	ChannelLayout string `json:"channel_layout"`
	SampleRate    int    `json:"sample_rate"`
	BitRate       int    `json:"bit_rate"`
	Default       bool   `json:"default"`
}

type SubtitleTrackInfo struct {
	TrackNumber  int    `json:"track_number"`
	Format       string `json:"format"`
	SourceName   string `json:"source_name"`
	Language     string `json:"language"`
	LanguageCode string `json:"language_code"`
	Name         string `json:"name,omitempty"`
	Default      bool   `json:"default"`
	Forced       bool   `json:"forced"`
}

type TitleInfo struct {
	Index             int                 `json:"index"`
	Name              string              `json:"name"`
	Path              string              `json:"path"`
	Container         string              `json:"container"`
	VideoCodec        string              `json:"video_codec"`
	Width             int                 `json:"width"`
	Height            int                 `json:"height"`
	PARNum            int                 `json:"par_num"`
	PARDen            int                 `json:"par_den"`
	FPSNum            int                 `json:"fps_num"`
	FPSDen            int                 `json:"fps_den"`
	DurationSeconds   int                 `json:"duration_seconds"`
	DurationTicks     int64               `json:"duration_ticks"`
	Crop              []int               `json:"crop"`
	LooseCrop         []int               `json:"loose_crop"`
	InterlaceDetected bool                `json:"interlace_detected"`
	AngleCount        int                 `json:"angle_count"`
	Color             ColorInfo           `json:"color"`
	Metadata          map[string]string   `json:"metadata,omitempty"`
	Chapters          []ChapterInfo       `json:"chapters"`
	AudioTracks       []AudioTrackInfo    `json:"audio_tracks"`
	SubtitleTracks    []SubtitleTrackInfo `json:"subtitle_tracks"`
}

type ScanResult struct {
	HandBrakeVersion string      `json:"handbrake_version"`
	MainFeature      int         `json:"main_feature"`
	Titles           []TitleInfo `json:"titles"`
}

// ValidateScanReq checks deterministic scan arguments before executing HandBrakeCLI.
func ValidateScanReq(req ScanReq) error {
	if err := ValidateInputSource(req.Input, "input"); err != nil {
		return err
	}
	_, err := buildScanArgs(req)
	return err
}

func (c *Client) Scan(ctx context.Context, req ScanReq) (ScanResult, error) {
	if err := ValidateInputSource(req.Input, "input"); err != nil {
		return ScanResult{}, err
	}
	args, err := buildScanArgs(req)
	if err != nil {
		return ScanResult{}, err
	}
	raw, err := c.invoke(ctx, req.Input, modeScan, keepStdout, args...)
	if err != nil {
		return ScanResult{}, err
	}
	return parseScanJSON(raw.stdout)
}

func buildScanArgs(req ScanReq) ([]string, error) {
	args := []string{"--json", "--scan", "--input", req.Input}
	if req.Title != nil {
		if *req.Title < 0 {
			return nil, &UsageError{Name: "title", HintKey: "non_negative", Reason: "title must be zero or greater"}
		}
		args = append(args, "--title", strconv.Itoa(*req.Title))
	} else if !req.MainFeature {
		args = append(args, "--title", "0")
	}
	if req.MainFeature {
		args = append(args, "--main-feature")
	}
	if req.MinDuration != nil {
		if *req.MinDuration < 0 {
			return nil, &UsageError{Name: "min-duration", HintKey: "non_negative", Reason: "min-duration must be zero or greater"}
		}
		args = append(args, "--min-duration", strconv.Itoa(*req.MinDuration))
	}
	if req.MaxDuration != nil {
		if *req.MaxDuration < 0 {
			return nil, &UsageError{Name: "max-duration", HintKey: "non_negative", Reason: "max-duration must be zero or greater"}
		}
		args = append(args, "--max-duration", strconv.Itoa(*req.MaxDuration))
	}
	if req.KeepDuplicateTitles {
		args = append(args, "--keep-duplicate-titles")
	}
	if req.Previews != "" {
		if err := ValidatePreviews(req.Previews); err != nil {
			return nil, err
		}
		args = append(args, "--previews", req.Previews)
	}
	if req.NoDVDNav {
		args = append(args, "--no-dvdnav")
	}
	if err := ValidateVerbose(req.Verbose); err != nil {
		return nil, err
	}
	if req.Verbose != nil {
		args = append(args, fmt.Sprintf("--verbose=%d", *req.Verbose))
	}
	return args, nil
}
