package client

import (
	"math"
	"math/bits"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Options holds the flags as the caller wrote them. An empty value keeps the default.
type Options struct {
	Views                []string
	Style, Width, Height string
	Window, Hop          string
	Start, Duration      string
	MinFreq, MaxFreq     string
}

// Layout describes the image and its grid of views.
type Layout struct {
	Views                        []string
	Style                        string
	Width, Height, Columns, Rows int
}

var (
	views   = []string{"spectrogram", "mel", "chroma", "hpss", "selfsim", "loudness", "tempogram", "mfcc", "flux"}
	styles  = []string{"classic", "magma", "inferno", "viridis", "gray", "claw"}
	formats = map[string]string{".png": "png", ".jpg": "jpg", ".jpeg": "jpg"}
	// banded lists the views that a frequency band changes, as sources/songsee-experiments.txt shows.
	banded = []string{"spectrogram", "mel", "mfcc"}
)

const (
	// The smallest side leaves room for each view of a full grid.
	minSide, maxSide = 64, 16_384
	maxPixels        = 50_000_000
	// maxValues bounds the memory of the analysis. The intake gives the measured sizes.
	maxValues  = 150_000_000
	maxWindow  = 1 << 20
	maxSeconds = 1e9
	maxHertz   = 1e9
)

// settings holds the checked options, with the arguments of songsee.
type settings struct {
	Layout
	format          string
	window, hop     int
	start, duration float64
	low, high       float64
	args            []string
}

func integer(name, value string, standard, low, high int) (int, error) {
	if value == "" {
		return standard, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < low || n > high {
		return 0, usage("range", "--%s must be from %d to %d", name, low, high)
	}
	return n, nil
}

func number(name, value string, high float64) (float64, error) {
	if value == "" {
		return 0, nil
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || !(n >= 0 && n <= high) {
		return 0, usage("range", "--%s must be from 0 to %.0f", name, high)
	}
	return n, nil
}

func (o Options) prepare(output string) (settings, error) {
	s := settings{Layout: Layout{Views: o.Views, Style: o.Style}, format: formats[strings.ToLower(filepath.Ext(output))]}
	if s.format == "" {
		return s, usage("format", "the output extension gives no image format")
	}
	if len(s.Views) == 0 {
		s.Views = []string{"spectrogram"}
	}
	for i, view := range s.Views {
		if !slices.Contains(views, view) || slices.Contains(s.Views[:i], view) {
			return s, usage("view", "--view must name different views")
		}
	}
	if s.Style == "" {
		s.Style = "classic"
	}
	if !slices.Contains(styles, s.Style) {
		return s, usage("style", "--style must name a palette")
	}
	s.Columns = int(math.Ceil(math.Sqrt(float64(len(s.Views)))))
	s.Rows = (len(s.Views) + s.Columns - 1) / s.Columns
	if (o.MinFreq != "" || o.MaxFreq != "") && !slices.ContainsFunc(s.Views, func(v string) bool { return slices.Contains(banded, v) }) {
		return s, usage("unbanded", "no chosen view has a frequency band")
	}
	if err := s.numbers(o); err != nil {
		return s, err
	}
	s.args = []string{
		"--viz=" + strings.Join(s.Views, ","), "--style=" + s.Style, "--format=" + s.format,
		"--width=" + strconv.Itoa(s.Width), "--height=" + strconv.Itoa(s.Height), "--window=" + strconv.Itoa(s.window), "--hop=" + strconv.Itoa(s.hop),
	}
	for _, f := range []struct {
		flag  string
		value float64
	}{{"--start=", s.start}, {"--duration=", s.duration}, {"--min-freq=", s.low}, {"--max-freq=", s.high}} {
		if f.value > 0 {
			s.args = append(s.args, f.flag+strconv.FormatFloat(f.value, 'f', -1, 64))
		}
	}
	return s, nil
}

func (s *settings) numbers(o Options) error {
	for _, f := range []struct {
		name, value         string
		standard, low, high int
		to                  *int
	}{
		{"width", o.Width, 1920, minSide, maxSide, &s.Width},
		{"height", o.Height, 1080, minSide, maxSide, &s.Height},
		{"window", o.Window, 2048, minSide, maxWindow, &s.window},
		{"hop", o.Hop, 512, 1, maxWindow, &s.hop},
	} {
		var err error
		if *f.to, err = integer(f.name, f.value, f.standard, f.low, f.high); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		name, value string
		high        float64
		to          *float64
	}{{"start", o.Start, maxSeconds, &s.start}, {"duration", o.Duration, maxSeconds, &s.duration}, {"min-freq", o.MinFreq, maxHertz, &s.low}, {"max-freq", o.MaxFreq, maxHertz, &s.high}} {
		var err error
		if *f.to, err = number(f.name, f.value, f.high); err != nil {
			return err
		}
	}
	switch {
	case s.Width*s.Height > maxPixels:
		return usage("pixels", "the image has more than %d pixels", maxPixels)
	case bits.OnesCount(uint(s.window)) != 1:
		return usage("window", "--window must be a power of two")
	case o.Duration != "" && s.duration == 0:
		return usage("duration", "--duration must be more than 0")
	case o.MaxFreq != "" && s.high <= s.low:
		return usage("band", "--max-freq must be more than --min-freq")
	}
	return nil
}

// fit checks the options against the audio, and returns the number of samples to draw.
// songsee draws the whole spectrum with exit 0 for a band that it cannot show.
func (s settings) fit(a audio) (int, error) {
	rate := float64(a.rate)
	length := float64(a.samples) / rate
	if s.start*rate >= float64(a.samples) {
		return 0, usage("start", "--start is past the end of the audio, which lasts %.3f seconds", length)
	}
	drawn := a.samples - int(s.start*rate)
	if s.duration > 0 && s.duration*rate < float64(drawn) {
		drawn = int(s.duration * rate)
	}
	if drawn < 1 {
		return 0, usage("duration", "--duration is shorter than one sample")
	}
	if s.low >= rate/2 || s.high > rate/2 {
		return 0, usage("nyquist", "the audio holds no frequency above %.10g Hz", rate/2)
	}
	step := rate / float64(s.window)
	if s.high > 0 && int(s.high/step) <= int(s.low/step) {
		return 0, usage("narrow", "the band is narrower than one frequency step of %.2f Hz", step)
	}
	frames := 1
	if drawn > s.window {
		frames += (drawn - s.window + s.hop - 1) / s.hop
	}
	if frames > maxValues/(s.window/2+1) {
		return 0, usage("memory", "the analysis of %.0f seconds needs too much memory", float64(drawn)/rate)
	}
	return drawn, nil
}
