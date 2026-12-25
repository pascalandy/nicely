package client

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"os"
	"strings"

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
	// Truncated tells that the file ends before the size that it declares.
	Truncated bool `json:"-"`
	empty     bool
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

// scan compares the size of the file with the sizes that a Matroska, RIFF, or MP4 file declares.
// The other formats declare no size.
func (m *Media) scan(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	head := make([]byte, 12)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	switch {
	case m.Container.Type == "Matroska":
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return err
		}
		found, err := scanMatroska(f, info.Size())
		m.Truncated, m.empty = err != nil, found.clusters == 0
	case bytes.HasPrefix(head, []byte("RIFF")) && n == 12:
		size := int64(binary.LittleEndian.Uint32(head[4:]))
		// A program that writes to a pipe leaves the size open.
		m.Truncated = size != 0xffffffff && size+8 > info.Size()
	case n == 12 && string(head[4:8]) == "ftyp":
		m.Truncated = cutBoxes(f, info.Size())
	}
	return nil
}

// cutBoxes tells whether the boxes of an MP4 file pass its end.
func cutBoxes(f *os.File, size int64) bool {
	head := make([]byte, 16)
	for at := int64(0); at < size; {
		n, _ := f.ReadAt(head, at)
		if n < 8 {
			return true
		}
		length := int64(binary.BigEndian.Uint32(head))
		if length == 1 && n == 16 {
			length = int64(binary.BigEndian.Uint64(head[8:]))
		}
		if length == 0 {
			return false
		}
		if length < 8 || length > size-at {
			return true
		}
		at += length
	}
	return false
}
