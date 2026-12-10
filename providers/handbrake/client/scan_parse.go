package client

import (
	"encoding/json"
	"fmt"
	"strings"
)

type rawVersionBlock struct {
	Version struct {
		Major int `json:"Major"`
		Minor int `json:"Minor"`
		Point int `json:"Point"`
	} `json:"Version"`
	VersionString string `json:"VersionString"`
}

type rawDuration struct {
	Hours   int    `json:"Hours"`
	Minutes int    `json:"Minutes"`
	Seconds int    `json:"Seconds"`
	Ticks   *int64 `json:"Ticks"`
}

func (d rawDuration) valid(requirePositive bool) bool {
	if d.Ticks == nil || d.Hours < 0 || d.Minutes < 0 || d.Seconds < 0 {
		return false
	}
	if requirePositive {
		return *d.Ticks > 0
	}
	return *d.Ticks >= 0
}

func (d rawDuration) totalSeconds() int {
	return d.Hours*3600 + d.Minutes*60 + d.Seconds
}

type rawTitleSet struct {
	MainFeature int `json:"MainFeature"`
	TitleList   []struct {
		AngleCount int `json:"AngleCount"`
		AudioList  []struct {
			Attributes struct {
				Default bool `json:"Default"`
			} `json:"Attributes"`
			BitRate       int    `json:"BitRate"`
			ChannelCount  int    `json:"ChannelCount"`
			ChannelLayout string `json:"ChannelLayout"`
			CodecName     string `json:"CodecName"`
			Description   string `json:"Description"`
			Language      string `json:"Language"`
			LanguageCode  string `json:"LanguageCode"`
			Name          string `json:"Name"`
			SampleRate    int    `json:"SampleRate"`
			TrackNumber   int    `json:"TrackNumber"`
		} `json:"AudioList"`
		ChapterList []struct {
			Duration rawDuration `json:"Duration"`
			Name     string      `json:"Name"`
		} `json:"ChapterList"`
		Color struct {
			BitDepth          int    `json:"BitDepth"`
			ChromaSubsampling string `json:"ChromaSubsampling"`
			Matrix            int    `json:"Matrix"`
			Primary           int    `json:"Primary"`
			Range             int    `json:"Range"`
			Transfer          int    `json:"Transfer"`
		} `json:"Color"`
		Container string      `json:"Container"`
		Crop      []int       `json:"Crop"`
		Duration  rawDuration `json:"Duration"`
		FrameRate struct {
			Den int `json:"Den"`
			Num int `json:"Num"`
		} `json:"FrameRate"`
		Geometry struct {
			Height int `json:"Height"`
			Width  int `json:"Width"`
			PAR    struct {
				Den int `json:"Den"`
				Num int `json:"Num"`
			} `json:"PAR"`
		} `json:"Geometry"`
		Index             int               `json:"Index"`
		InterlaceDetected bool              `json:"InterlaceDetected"`
		LooseCrop         []int             `json:"LooseCrop"`
		Metadata          map[string]string `json:"Metadata"`
		Name              string            `json:"Name"`
		Path              string            `json:"Path"`
		SubtitleList      []struct {
			Attributes struct {
				Default bool `json:"Default"`
				Forced  bool `json:"Forced"`
			} `json:"Attributes"`
			Format       string `json:"Format"`
			Language     string `json:"Language"`
			LanguageCode string `json:"LanguageCode"`
			Name         string `json:"Name"`
			SourceName   string `json:"SourceName"`
			TrackNumber  int    `json:"TrackNumber"`
		} `json:"SubtitleList"`
		VideoCodec string `json:"VideoCodec"`
	} `json:"TitleList"`
}

func parseScanJSON(stdout []byte) (ScanResult, error) {
	text := string(stdout)
	var ver rawVersionBlock
	if err := decodeLabeledJSON(text, "Version:", &ver); err != nil {
		return ScanResult{}, malformed("scan version block")
	}
	var set rawTitleSet
	if err := decodeLabeledJSON(text, "JSON Title Set:", &set); err != nil {
		return ScanResult{}, malformed("scan title set")
	}
	if set.TitleList == nil {
		return ScanResult{}, malformed("scan title list")
	}
	version := fmt.Sprintf("%d.%d.%d", ver.Version.Major, ver.Version.Minor, ver.Version.Point)
	if ver.Version.Major == 0 && ver.Version.Minor == 0 && ver.Version.Point == 0 {
		version = strings.TrimSpace(ver.VersionString)
	}
	if version == "" {
		return ScanResult{}, malformed("scan version block")
	}
	titles := make([]TitleInfo, 0, len(set.TitleList))
	for _, t := range set.TitleList {
		if t.Index < 1 || strings.TrimSpace(t.Path) == "" || strings.TrimSpace(t.Container) == "" ||
			strings.TrimSpace(t.VideoCodec) == "" || t.Geometry.Width <= 0 || t.Geometry.Height <= 0 ||
			t.Geometry.PAR.Num <= 0 || t.Geometry.PAR.Den <= 0 ||
			t.FrameRate.Num <= 0 || t.FrameRate.Den <= 0 || !t.Duration.valid(true) {
			return ScanResult{}, malformed("scan title fields")
		}
		chapters := make([]ChapterInfo, 0, len(t.ChapterList))
		for i, ch := range t.ChapterList {
			if !ch.Duration.valid(false) {
				return ScanResult{}, malformed("scan chapter duration")
			}
			chapters = append(chapters, ChapterInfo{
				Index:           i + 1,
				Name:            ch.Name,
				DurationSeconds: ch.Duration.totalSeconds(),
				DurationTicks:   *ch.Duration.Ticks,
			})
		}
		audio := make([]AudioTrackInfo, 0, len(t.AudioList))
		for _, a := range t.AudioList {
			if a.TrackNumber < 1 || strings.TrimSpace(a.CodecName) == "" || a.SampleRate <= 0 || a.ChannelCount <= 0 {
				return ScanResult{}, malformed("scan audio track")
			}
			audio = append(audio, AudioTrackInfo{
				TrackNumber:   a.TrackNumber,
				CodecName:     a.CodecName,
				Language:      a.Language,
				LanguageCode:  a.LanguageCode,
				Name:          a.Name,
				Description:   a.Description,
				ChannelCount:  a.ChannelCount,
				ChannelLayout: a.ChannelLayout,
				SampleRate:    a.SampleRate,
				BitRate:       a.BitRate,
				Default:       a.Attributes.Default,
			})
		}
		subs := make([]SubtitleTrackInfo, 0, len(t.SubtitleList))
		for _, s := range t.SubtitleList {
			if s.TrackNumber < 1 || strings.TrimSpace(s.Format) == "" {
				return ScanResult{}, malformed("scan subtitle track")
			}
			subs = append(subs, SubtitleTrackInfo{
				TrackNumber:  s.TrackNumber,
				Format:       s.Format,
				SourceName:   s.SourceName,
				Language:     s.Language,
				LanguageCode: s.LanguageCode,
				Name:         s.Name,
				Default:      s.Attributes.Default,
				Forced:       s.Attributes.Forced,
			})
		}
		crop := t.Crop
		if crop == nil {
			crop = []int{}
		}
		loose := t.LooseCrop
		if loose == nil {
			loose = []int{}
		}
		titles = append(titles, TitleInfo{
			Index:             t.Index,
			Name:              t.Name,
			Path:              t.Path,
			Container:         t.Container,
			VideoCodec:        t.VideoCodec,
			Width:             t.Geometry.Width,
			Height:            t.Geometry.Height,
			PARNum:            t.Geometry.PAR.Num,
			PARDen:            t.Geometry.PAR.Den,
			FPSNum:            t.FrameRate.Num,
			FPSDen:            t.FrameRate.Den,
			DurationSeconds:   t.Duration.totalSeconds(),
			DurationTicks:     *t.Duration.Ticks,
			Crop:              crop,
			LooseCrop:         loose,
			InterlaceDetected: t.InterlaceDetected,
			AngleCount:        t.AngleCount,
			Color: ColorInfo{
				BitDepth:          t.Color.BitDepth,
				ChromaSubsampling: t.Color.ChromaSubsampling,
				Range:             t.Color.Range,
				Primary:           t.Color.Primary,
				Transfer:          t.Color.Transfer,
				Matrix:            t.Color.Matrix,
			},
			Metadata:       t.Metadata,
			Chapters:       chapters,
			AudioTracks:    audio,
			SubtitleTracks: subs,
		})
	}
	return ScanResult{HandBrakeVersion: version, MainFeature: set.MainFeature, Titles: titles}, nil
}

func decodeLabeledJSON(text, label string, out any) error {
	_, rest, ok := strings.Cut(text, label)
	if !ok {
		return malformed(label)
	}
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(rest)))
	if err := dec.Decode(out); err != nil {
		return malformed(label)
	}
	return nil
}
