package client

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Track is one track of a file, as mkvmerge names it.
type Track struct {
	ID         int            `json:"id"`
	Type       string         `json:"type"`
	Codec      string         `json:"codec"`
	Properties map[string]any `json:"properties"`
}

func (t Track) text(name string) string {
	switch v := t.Properties[name].(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	}
	return ""
}

func (t Track) number(name string) int64 {
	n, _ := t.Properties[name].(json.Number)
	value, _ := n.Int64()
	return value
}

type entries struct {
	Entries int  `json:"num_entries"`
	Track   *int `json:"track_id"`
}

func count(list []entries) int {
	total := 0
	for _, e := range list {
		total += e.Entries
	}
	return total
}

// Attachment is one file that a Matroska file holds.
type Attachment struct {
	ID          int    `json:"id"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	Description string `json:"description"`
	Size        int64  `json:"size"`
}

// Media describes one file. The JSON keys are those of mkvmerge -J.
type Media struct {
	Container struct {
		Type       string `json:"type"`
		Recognized bool   `json:"recognized"`
		Supported  bool   `json:"supported"`
		Properties struct {
			Title    string `json:"title"`
			Date     string `json:"date_utc"`
			Duration int64  `json:"duration"`
			Previous string `json:"previous_segment_uid"`
			Next     string `json:"next_segment_uid"`
		} `json:"properties"`
	} `json:"container"`
	Tracks      []Track      `json:"tracks"`
	Attachments []Attachment `json:"attachments"`
	Chapters    []entries    `json:"chapters"`
	GlobalTags  []entries    `json:"global_tags"`
	TrackTags   []entries    `json:"track_tags"`
	Errors      []string     `json:"errors"`
	Version     int          `json:"identification_format_version"`
	// Truncated tells that the file ends too early, or that its parts do not have the sizes that it declares.
	Truncated bool `json:"-"`
	empty     bool
	// frames counts the frames of each track number of a Matroska file. Declared is the length that a FLAC file gives.
	frames   map[uint64]int64
	declared time.Duration
}

// Title gives the title of the file, and an empty text without one.
func (m Media) Title() string { return m.Container.Properties.Title }

// DurationMS gives the duration, and 0 when the file does not declare one.
func (m Media) DurationMS() int64 { return m.Container.Properties.Duration / 1e6 }

// Linked tells whether the file names the file before or after it.
func (m Media) Linked() bool {
	return m.Container.Properties.Previous != "" || m.Container.Properties.Next != ""
}

// ChapterCount counts the chapters of each edition.
func (m Media) ChapterCount() int { return count(m.Chapters) }

// GlobalTagCount counts the tags of the whole file.
func (m Media) GlobalTagCount() int { return count(m.GlobalTags) }

// TrackTagCount counts the tags of single tracks.
func (m Media) TrackTagCount() int { return count(m.TrackTags) }

// videoFrames counts the frames of the first video track, and gives 0 when the file does not show them.
func (m Media) videoFrames() int64 {
	for _, t := range m.Tracks {
		if t.Type == video {
			return m.frames[uint64(t.number("number"))]
		}
	}
	return 0
}

// Count counts the tracks of one type.
func (m Media) Count(kind string) int {
	n := 0
	for _, t := range m.Tracks {
		if t.Type == kind {
			n++
		}
	}
	return n
}

// Inspect describes one local file.
func (c Client) Inspect(ctx context.Context, call provider.Call, path string) (Media, error) {
	if err := checkInput(path); err != nil {
		return Media{}, err
	}
	m, err := c.identify(ctx, call, path)
	if err != nil {
		return m, err
	}
	return m, m.scan(path)
}

func (c Client) identify(ctx context.Context, call provider.Call, path string) (Media, error) {
	var m Media
	ended, err := c.exec(ctx, call, path, "-J", pathArg(path))
	if err != nil {
		return m, err
	}
	decoder := json.NewDecoder(bytes.NewReader(ended.Stdout))
	decoder.UseNumber()
	if decoder.Decode(&m) != nil {
		return m, errShape
	}
	// An answer with an error has no version of its form.
	if len(m.Errors) > 0 {
		return m, mapFailure(strings.TrimSpace(m.Errors[0]), path)
	}
	if m.Version == 0 {
		return m, errShape
	}
	if ended.Exit > 1 {
		return m, errFailed
	}
	if !m.Container.Recognized || !m.Container.Supported {
		return m, refused(CodeNotRecognized, "not-recognized", path, "unknown format")
	}
	return m, nil
}

// source identifies an input of a mux. mkvmerge muxes a cut file without a word, so it refuses one.
func (c Client) source(ctx context.Context, call provider.Call, path string) (Media, error) {
	m, err := c.Inspect(ctx, call, path)
	switch {
	case err != nil:
		return m, err
	case m.Truncated:
		return m, refused(CodeDamagedInput, "damaged", path, "%s", errCut)
	case m.empty || len(m.Tracks) == 0:
		return m, refused(CodeNoContent, "no-tracks", path, "no track with content")
	}
	return m, nil
}
