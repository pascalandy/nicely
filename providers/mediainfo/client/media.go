package client

import (
	"context"
	"encoding/json"
	"math"
	"strconv"

	"github.com/pascalandy/nicely/sdk/provider"
)

// Kinds holds the stream kinds of mediainfo, in its order.
var Kinds = []string{"General", "Video", "Audio", "Text", "Other", "Image", "Menu"}

// Media is what mediainfo knows about one file.
type Media struct {
	// Streams holds the streams as mediainfo names their fields. The first one is General, the file itself.
	Streams []map[string]any
	Counts  map[string]int
	Format  string
	// Fields counts the fields of all streams.
	Fields, ConformanceErrors, BlockedReferences int
	FileSize, DurationMS                         int64
	Truncated                                    bool
}

// Inspect reads the streams of one file.
func (c Client) Inspect(ctx context.Context, call provider.Call, input string, full bool, speed string) (Media, error) {
	options, err := speedOption(speed)
	if err != nil {
		return Media{}, err
	}
	if full {
		options = append(options, "--Full")
	}
	if err := c.open(ctx, call, input); err != nil {
		return Media{}, err
	}
	return c.inspect(ctx, call, input, options...)
}

func speedOption(speed string) ([]string, error) {
	if speed == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(speed, 64)
	if err != nil || !(v >= 0 && v <= 1) {
		return nil, invalid("speed", "invalid --parse-speed value")
	}
	return []string{"--ParseSpeed=" + strconv.FormatFloat(v, 'f', -1, 64)}, nil
}

func (c Client) inspect(ctx context.Context, call provider.Call, input string, options ...string) (Media, error) {
	data, blocked, err := c.capture(ctx, call, input, append(options, "--Output=JSON")...)
	if err != nil {
		return Media{}, err
	}
	m, err := parseMedia(data)
	if err != nil {
		return Media{}, err
	}
	m.BlockedReferences = blocked
	if m.Format == "" {
		return Media{}, &NotRecognizedError{input}
	}
	return m, nil
}

func parseMedia(data []byte) (Media, error) {
	var doc struct {
		Media *struct {
			Track []map[string]any `json:"track"`
		} `json:"media"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || doc.Media == nil || len(doc.Media.Track) == 0 {
		return Media{}, errShape
	}
	m := Media{Streams: doc.Media.Track, Counts: map[string]int{}}
	for _, kind := range Kinds {
		m.Counts[kind] = 0
	}
	for i, s := range m.Streams {
		kind, _ := s["@type"].(string)
		if _, known := m.Counts[kind]; !known || (i == 0) != (kind == "General") {
			return Media{}, errShape
		}
		m.Counts[kind]++
		m.Fields += len(s) - 1
		if extra, ok := s["extra"].(map[string]any); ok {
			m.Truncated = m.Truncated || extra["IsTruncated"] == "Yes"
			m.ConformanceErrors += leaves(extra["ConformanceErrors"])
		}
	}
	general := m.Streams[0]
	m.Format, _ = general["Format"].(string)
	var err error
	if m.FileSize, err = number(general["FileSize"], 1); err != nil {
		return Media{}, err
	}
	if general["Duration"] != nil {
		m.DurationMS, err = number(general["Duration"], 1000)
	}
	return m, err
}

func number(value any, scale float64) (int64, error) {
	text, _ := value.(string)
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || !(v >= 0 && v*scale < math.MaxInt64) {
		return 0, errShape
	}
	return int64(math.Round(v * scale)), nil
}

// leaves counts the messages of a nested report.
func leaves(value any) int {
	n := 0
	switch v := value.(type) {
	case string:
		return 1
	case []any:
		for _, item := range v {
			n += leaves(item)
		}
	case map[string]any:
		for _, item := range v {
			n += leaves(item)
		}
	}
	return n
}
