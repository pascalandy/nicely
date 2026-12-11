package client

type rawVideoStream struct {
	Codec            *string  `json:"codec"`
	FPS              *string  `json:"fps"`
	Resolution       *[]int   `json:"resolution"`
	AspectRatio      *[]int   `json:"aspect_ratio"`
	PixelAspectRatio *string  `json:"pixel_aspect_ratio"`
	Duration         *float64 `json:"duration"`
	PixFmt           *string  `json:"pix_fmt"`
	Timebase         *string  `json:"timebase"`
	Bitrate          *int64   `json:"bitrate"`
	Lang             *string  `json:"lang"`
}

type rawAudioStream struct {
	Codec      *string  `json:"codec"`
	Layout     *string  `json:"layout"`
	SampleRate *int     `json:"samplerate"`
	Duration   *float64 `json:"duration"`
	Bitrate    *int64   `json:"bitrate"`
	Lang       *string  `json:"lang"`
	Decodable  *bool    `json:"decodable"`
}

type rawSubtitleStream struct {
	Duration *float64 `json:"duration"`
	CodecID  *int     `json:"codecId"`
	Lang     *string  `json:"lang"`
}

func decodeVideoStreams(raw []rawVideoStream) ([]VideoStream, error) {
	out := make([]VideoStream, 0, len(raw))
	for _, s := range raw {
		if s.Codec == nil || s.FPS == nil || s.Resolution == nil || len(*s.Resolution) != 2 ||
			s.AspectRatio == nil || len(*s.AspectRatio) != 2 || s.PixelAspectRatio == nil ||
			s.Duration == nil || s.PixFmt == nil || s.Timebase == nil || s.Bitrate == nil || s.Lang == nil {
			return nil, malformed("info video stream")
		}
		out = append(out, VideoStream{
			Codec:            *s.Codec,
			FPS:              *s.FPS,
			Resolution:       *s.Resolution,
			AspectRatio:      *s.AspectRatio,
			PixelAspectRatio: *s.PixelAspectRatio,
			Duration:         *s.Duration,
			PixFmt:           *s.PixFmt,
			Timebase:         *s.Timebase,
			Bitrate:          *s.Bitrate,
			Lang:             *s.Lang,
		})
	}
	return out, nil
}

func decodeAudioStreams(raw []rawAudioStream) ([]AudioStream, error) {
	out := make([]AudioStream, 0, len(raw))
	for _, s := range raw {
		if s.Codec == nil || s.Layout == nil || s.SampleRate == nil ||
			s.Duration == nil || s.Bitrate == nil || s.Lang == nil || s.Decodable == nil {
			return nil, malformed("info audio stream")
		}
		out = append(out, AudioStream{
			Codec:      *s.Codec,
			Layout:     *s.Layout,
			SampleRate: *s.SampleRate,
			Duration:   *s.Duration,
			Bitrate:    *s.Bitrate,
			Lang:       *s.Lang,
			Decodable:  *s.Decodable,
		})
	}
	return out, nil
}

func decodeSubtitleStreams(raw []rawSubtitleStream) ([]SubtitleStream, error) {
	out := make([]SubtitleStream, 0, len(raw))
	for _, s := range raw {
		if s.Duration == nil || s.CodecID == nil || s.Lang == nil {
			return nil, malformed("info subtitle stream")
		}
		out = append(out, SubtitleStream{
			Duration: *s.Duration,
			CodecID:  *s.CodecID,
			Lang:     *s.Lang,
		})
	}
	return out, nil
}
