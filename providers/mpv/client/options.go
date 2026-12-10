package client

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

type TrackOpts struct {
	Vid      string
	Aid      string
	Sid      string
	Alang    string
	Slang    string
	SubFiles []string
}

type RangeOpts struct {
	Start  string
	End    string
	Length string
	Frames *int
}

type RawVideoOpts struct {
	Demuxer string
	Width   *int
	Height  *int
	Format  string
	FPS     *float64
}

type FilterOpts struct {
	VideoFilters []string
	AudioFilters []string
	Speed        *float64
	SwsAllowZimg string
}

type CommonOpts struct {
	MsgLevel    string
	HTTPHeaders []string
}

const msgLevelFloor = "encode=info,vo/lavc=warn,ao/lavc=warn,vo/image=warn,ao/pcm=info,recorder=warn,file=warn,cplayer=info"

var (
	validProfiles = []string{"fast", "high-quality", "gpu-hq", "low-latency", "sw-fast", "default"}
	validHwdecs   = []string{
		"no", "auto", "auto-safe", "auto-copy", "vaapi", "vaapi-copy",
		"vdpau", "vdpau-copy", "nvdec", "nvdec-copy", "vulkan", "vulkan-copy",
		"videotoolbox", "videotoolbox-copy",
	}
	validVideoOutputs = []string{
		"auto", "null", "gpu", "gpu-next", "x11", "wlshm",
		"dmabuf-wayland", "vaapi", "vdpau", "xv", "sdl", "drm", "tct", "sixel", "kitty",
	}
	validAudioOutputs = []string{
		"auto", "null", "pipewire", "pulse", "alsa", "jack", "openal", "sdl", "sndio",
	}
	validImageFormats = []string{"jpg", "jpeg", "png", "webp", "jxl", "avif"}
)

// BuildCommonArgs validates shared verbosity and HTTP header flags.
func BuildCommonArgs(opts CommonOpts) ([]string, error) {
	var args []string
	if opts.MsgLevel != "" {
		if strings.ContainsAny(opts.MsgLevel, "\r\n") {
			return nil, &UsageError{Name: "msg-level", Reason: "msg-level must not contain newlines"}
		}
		args = append(args, "--msg-level="+opts.MsgLevel+","+msgLevelFloor)
	}
	if len(opts.HTTPHeaders) > 0 {
		args = append(args, "--http-header-fields=")
		for _, h := range opts.HTTPHeaders {
			key, _, found := strings.Cut(h, ":")
			if !found || strings.TrimSpace(key) == "" || strings.ContainsAny(h, "\r\n") {
				return nil, &UsageError{Name: "http-header", HintKey: "http_header", Reason: "http header must have Name: value syntax"}
			}
			args = append(args, "--http-header-fields-append="+h)
		}
	}
	return args, nil
}

func buildCommonArgs(opts CommonOpts) ([]string, error) {
	return BuildCommonArgs(opts)
}

// BuildTrackArgs validates video, audio, and subtitle track selection flags.
func BuildTrackArgs(opts TrackOpts) ([]string, error) {
	var args []string
	for _, spec := range []struct{ flag, name, value string }{
		{"--vid=", "vid", opts.Vid},
		{"--aid=", "aid", opts.Aid},
		{"--sid=", "sid", opts.Sid},
	} {
		if spec.value == "" {
			continue
		}
		if err := validateTrackSelector(spec.name, spec.value); err != nil {
			return nil, err
		}
		args = append(args, spec.flag+spec.value)
	}
	if opts.Alang != "" {
		args = append(args, "--alang="+opts.Alang)
	}
	if opts.Slang != "" {
		args = append(args, "--slang="+opts.Slang)
	}
	for _, sub := range opts.SubFiles {
		if err := ValidateInputFile(sub, "sub-file"); err != nil {
			return nil, err
		}
		args = append(args, "--sub-file="+sub)
	}
	return args, nil
}

func buildTrackArgs(opts TrackOpts) ([]string, error) {
	return BuildTrackArgs(opts)
}

// BuildRangeArgs validates playback range and frame-limit flags.
func BuildRangeArgs(opts RangeOpts) ([]string, error) {
	var args []string
	for _, spec := range []struct{ flag, name, value string }{
		{"--start=", "start", opts.Start},
		{"--end=", "end", opts.End},
		{"--length=", "length", opts.Length},
	} {
		if spec.value == "" {
			continue
		}
		if !validTimeSpec(spec.value) {
			return nil, &UsageError{Name: spec.name, HintKey: "time_spec", Reason: "invalid mpv time or position specification"}
		}
		args = append(args, spec.flag+spec.value)
	}
	if opts.Frames != nil {
		if *opts.Frames < 0 || *opts.Frames > 2147483647 {
			return nil, rangeError("frames", 0, 2147483647)
		}
		args = append(args, fmt.Sprintf("--frames=%d", *opts.Frames))
	}
	return args, nil
}

func buildRangeArgs(opts RangeOpts) ([]string, error) {
	return BuildRangeArgs(opts)
}

// BuildRawVideoArgs validates demuxer and rawvideo geometry flags.
func BuildRawVideoArgs(opts RawVideoOpts) ([]string, error) {
	var args []string
	if opts.Demuxer != "" {
		args = append(args, "--demuxer="+opts.Demuxer)
	}
	if opts.Width != nil {
		if *opts.Width < 1 || *opts.Width > 8192 {
			return nil, rangeError("rawvideo-width", 1, 8192)
		}
		args = append(args, fmt.Sprintf("--demuxer-rawvideo-w=%d", *opts.Width))
	}
	if opts.Height != nil {
		if *opts.Height < 1 || *opts.Height > 8192 {
			return nil, rangeError("rawvideo-height", 1, 8192)
		}
		args = append(args, fmt.Sprintf("--demuxer-rawvideo-h=%d", *opts.Height))
	}
	if opts.Format != "" {
		args = append(args, "--demuxer-rawvideo-mp-format="+opts.Format)
	}
	if opts.FPS != nil {
		if math.IsNaN(*opts.FPS) || math.IsInf(*opts.FPS, 0) || *opts.FPS < 0.001 || *opts.FPS > 1000 {
			return nil, &UsageError{Name: "rawvideo-fps", HintKey: "rawvideo_fps", Reason: "rawvideo fps must be between 0.001 and 1000"}
		}
		args = append(args, "--demuxer-rawvideo-fps="+strconv.FormatFloat(*opts.FPS, 'f', -1, 64))
	}
	return args, nil
}

// BuildFilterArgs validates video filter, audio filter, scaler, and speed flags.
func BuildFilterArgs(opts FilterOpts) ([]string, error) {
	var args []string
	if len(opts.VideoFilters) > 0 {
		args = append(args, "--vf="+strings.Join(opts.VideoFilters, ","))
	}
	if len(opts.AudioFilters) > 0 {
		args = append(args, "--af="+strings.Join(opts.AudioFilters, ","))
	}
	if opts.Speed != nil {
		if math.IsNaN(*opts.Speed) || math.IsInf(*opts.Speed, 0) || *opts.Speed < 0.01 || *opts.Speed > 100 {
			return nil, &UsageError{Name: "speed", HintKey: "speed", Reason: "speed must be between 0.01 and 100"}
		}
		args = append(args, "--speed="+strconv.FormatFloat(*opts.Speed, 'f', -1, 64))
	}
	if opts.SwsAllowZimg != "" {
		if err := validateChoice("sws-allow-zimg", opts.SwsAllowZimg, []string{"yes", "no"}); err != nil {
			return nil, err
		}
		args = append(args, "--sws-allow-zimg="+opts.SwsAllowZimg)
	}
	return args, nil
}

func buildFilterArgs(opts FilterOpts) ([]string, error) {
	return BuildFilterArgs(opts)
}

func validateTrackSelector(name, value string) error {
	if value == "no" || value == "auto" {
		return nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 0 || n > 8190 {
		return &UsageError{Name: name, HintKey: "track_id", Reason: "track selector must be no, auto, or 0..8190"}
	}
	return nil
}

func validateChoice(name, value string, allowed []string) error {
	if value == "" || slices.Contains(allowed, value) {
		return nil
	}
	return &UsageError{
		Name:     name,
		HintKey:  "choices",
		HintData: map[string]any{"Choices": allowed},
		Reason:   "unsupported option value",
	}
}

func validateKeyValues(name string, pairs []string) (string, error) {
	encoded := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		key, val, found := strings.Cut(pair, "=")
		if !found || strings.TrimSpace(key) == "" {
			return "", &UsageError{Name: name, HintKey: "key_value", Reason: "option must use key=value syntax"}
		}
		encoded = append(encoded, key+"="+mpvQuote(val))
	}
	return strings.Join(encoded, ","), nil
}

func validTimeSpec(s string) bool {
	if s == "" || s == "none" {
		return false
	}
	if chap, ok := strings.CutPrefix(s, "#"); ok {
		n, err := strconv.Atoi(chap)
		return err == nil && n >= 1
	}
	if pct, ok := strings.CutSuffix(s, "%"); ok {
		v, err := strconv.ParseFloat(pct, 64)
		return err == nil && !math.IsNaN(v) && v >= 0 && v <= 100
	}
	body := s
	if body[0] == '+' || body[0] == '-' {
		body = body[1:]
		if body == "" {
			return false
		}
	}
	parts := strings.Split(body, ":")
	if len(parts) > 3 {
		return false
	}
	for i, part := range parts {
		if part == "" {
			return false
		}
		if i == len(parts)-1 {
			v, err := strconv.ParseFloat(part, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				return false
			}
		} else {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return false
			}
		}
	}
	return true
}

// mpvQuote uses mpv's fixed-length %n% escaping so commas and spaces pass safely.
func mpvQuote(value string) string {
	return fmt.Sprintf("%%%d%%%s", len(value), value)
}

func rangeError(name string, minVal, maxVal int) *UsageError {
	return &UsageError{
		Name:     name,
		HintKey:  "range",
		HintData: map[string]any{"Min": minVal, "Max": maxVal},
		Reason:   "value out of range",
	}
}
